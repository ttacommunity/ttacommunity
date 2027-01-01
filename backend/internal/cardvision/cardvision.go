// Package cardvision parses Through the Ages end-screen screenshots into canonical leader and wonder IDs via Gemini.
package cardvision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/ttacards"
)

const (
	// MaxImageBytes caps uploaded screenshots at 5 MB.
	MaxImageBytes  = 5 << 20
	defaultModel   = "gemini-3.5-flash-lite"
	defaultBase    = "https://generativelanguage.googleapis.com"
	attemptTimeout = 20 * time.Second
)

var fallbackModels = []string{
	"gemini-3.5-flash-lite",
	"gemini-3.6-flash",
	"gemini-3.8-flash",
}

var (
	// ErrNotConfigured is returned when no Gemini API key is set.
	ErrNotConfigured = errors.New("screenshot parsing is not configured")
	// ErrNeedsOwnKey means reading the screenshot needs Gemini, and the caller sent no key of their own.
	ErrNeedsOwnKey = errors.New("reading this screenshot needs your own Gemini API key")
	// ErrBadImage is returned when the image type or size is unsupported.
	ErrBadImage = errors.New("invalid screenshot")
	// ErrUpstream is returned when Gemini rejects the request (e.g. bad API key or quota).
	ErrUpstream = errors.New("gemini API error")
)

// UpstreamError carries Gemini's HTTP status and safe error message.
type UpstreamError struct {
	Status  int
	Message string
}

func (e *UpstreamError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("gemini error (%d): %s", e.Status, e.Message)
	}
	return fmt.Sprintf("gemini returned status %d", e.Status)
}

func (e *UpstreamError) Unwrap() error { return ErrUpstream }

// SeatPlayer identifies one seat in the game so the vision model and pill detector map each player row to its seat.
type SeatPlayer struct {
	Seat      int
	Player    string
	Placement int
	Culture   float64
}

// Parser calls Gemini Vision to extract leaders and wonders per seat from an Online Game Results screenshot.
type Parser struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

// New returns a Parser; an empty apiKey disables parsing (ParseScreenshot returns ErrNotConfigured).
func New(apiKey, model string) *Parser {
	if strings.TrimSpace(model) == "" {
		model = defaultModel
	}
	return &Parser{
		apiKey:  strings.TrimSpace(apiKey),
		model:   strings.TrimSpace(model),
		baseURL: defaultBase,
		client:  &http.Client{Timeout: 45 * time.Second},
	}
}

// String redacts the API key so it cannot leak into logs.
func (p *Parser) String() string {
	return fmt.Sprintf("cardvision.Parser{model:%q, configured:%v}", p.model, p.apiKey != "")
}

// Configured reports whether an API key is set.
func (p *Parser) Configured() bool {
	return p != nil && p.apiKey != ""
}

// ParseScreenshotWithSprites matches leader and wonder icons locally against the embedded 80-card sprite library
// merged with any admin-learned sprites from the database (instant, zero AI tokens, no API key needed).
// Only falls back to Gemini Vision if pill detection fails and an API key is configured.
// serverKey says whether the server's own key may stand in when apiKeyOverride is empty; without it that is ErrNeedsOwnKey.
func (p *Parser) ParseScreenshotWithSprites(ctx context.Context, apiKeyOverride string, serverKey bool, mimeType string, imageBytes []byte, seats []SeatPlayer, extra []store.CardSprite) (ParseResult, error) {
	switch mimeType {
	case "image/png", "image/jpeg", "image/webp":
	default:
		return ParseResult{}, fmt.Errorf("%w: unsupported mime type %q (use PNG, JPEG, or WebP)", ErrBadImage, mimeType)
	}
	if len(imageBytes) == 0 || len(imageBytes) > MaxImageBytes {
		return ParseResult{}, fmt.Errorf("%w: image must be 1 byte to 5 MB", ErrBadImage)
	}

	if res, ok := MatchBakedScreenshot(imageBytes, seats, extra); ok {
		return res, nil
	}

	key := strings.TrimSpace(apiKeyOverride)
	if key == "" && !serverKey {
		return ParseResult{}, ErrNeedsOwnKey
	}
	if key == "" && p != nil {
		key = p.apiKey
	}
	if key == "" {
		return ParseResult{}, fmt.Errorf("%w: could not locate player result rows in this screenshot — crop around the Online Game Results panel", ErrBadImage)
	}

	aiSeats, err := p.ParseScreenshot(ctx, key, mimeType, imageBytes, seats)
	if err != nil {
		return ParseResult{}, err
	}
	learnedL, learnedW := CountLearnedSprites(nil)
	return ParseResult{
		Seats:          aiSeats,
		DetectedIcons:  []DetectedIcon{},
		LearnedLeaders: learnedL,
		LearnedWonders: learnedW,
		UsedAI:         true,
	}, nil
}

func seatsFromIcons(icons []DetectedIcon, expected []SeatPlayer) []store.SeatCardsInput {
	bySeat := map[int]*store.SeatCardsInput{}
	for _, ic := range icons {
		if ic.CardID == "" {
			continue
		}
		sc := bySeat[ic.Seat]
		if sc == nil {
			sc = &store.SeatCardsInput{Seat: ic.Seat}
			bySeat[ic.Seat] = sc
		}
		if ic.Kind == ttacards.KindLeader {
			sc.Leaders = append(sc.Leaders, ic.CardID)
		} else {
			sc.Wonders = append(sc.Wonders, ic.CardID)
		}
	}
	raw := make([]store.SeatCardsInput, 0, len(bySeat))
	for _, sc := range bySeat {
		raw = append(raw, *sc)
	}
	return normalizeSeats(raw, expected)
}

// ParseScreenshot extracts leaders and wonders for each seat from an end-screen screenshot.
// If apiKeyOverride is non-empty, it is used for this request instead of the server's configured key.
func (p *Parser) ParseScreenshot(ctx context.Context, apiKeyOverride, mimeType string, imageBytes []byte, seats []SeatPlayer) ([]store.SeatCardsInput, error) {
	key := strings.TrimSpace(apiKeyOverride)
	if key == "" && p != nil {
		key = p.apiKey
	}
	if key == "" {
		return nil, ErrNotConfigured
	}
	switch mimeType {
	case "image/png", "image/jpeg", "image/webp":
	default:
		return nil, fmt.Errorf("%w: unsupported mime type %q (use PNG, JPEG, or WebP)", ErrBadImage, mimeType)
	}
	if len(imageBytes) == 0 || len(imageBytes) > MaxImageBytes {
		return nil, fmt.Errorf("%w: image must be 1 byte to 5 MB", ErrBadImage)
	}

	models := p.modelChain()
	var lastErr error
	for i, model := range models {
		got, err := p.callModel(ctx, key, model, mimeType, imageBytes, seats)
		if err == nil {
			return got, nil
		}
		lastErr = err
		if i == len(models)-1 || !shouldFallback(err) {
			return nil, err
		}
	}
	return nil, lastErr
}

func (p *Parser) modelChain() []string {
	out := []string{p.model}
	for _, m := range fallbackModels {
		if m != p.model {
			out = append(out, m)
		}
	}
	return out
}

func shouldFallback(err error) bool {
	var up *UpstreamError
	if !errors.As(err, &up) {
		return false
	}
	return up.Status == http.StatusServiceUnavailable ||
		up.Status == http.StatusTooManyRequests ||
		up.Status == http.StatusGatewayTimeout ||
		up.Status == http.StatusNotFound
}

func thinkingLevelFor(model string) string {
	if strings.Contains(model, "3.8-flash") {
		return "low"
	}
	return "minimal"
}

func (p *Parser) callModel(ctx context.Context, key, model, mimeType string, imageBytes []byte, seats []SeatPlayer) ([]store.SeatCardsInput, error) {
	reqBody := buildRequest(model, mimeType, imageBytes, seats)
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshaling gemini request: %w", err)
	}
	attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	url := fmt.Sprintf("%s/v1beta/models/%s:generateContent", strings.TrimRight(p.baseURL, "/"), model)
	req, err := http.NewRequestWithContext(attemptCtx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("building gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", key)

	resp, err := p.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(attemptCtx.Err(), context.DeadlineExceeded) {
			return nil, &UpstreamError{Status: http.StatusGatewayTimeout, Message: "request timed out waiting for Gemini (" + model + "); try again or crop the screenshot closer to the results panel"}
		}
		return nil, &UpstreamError{Status: http.StatusBadGateway, Message: "could not reach Gemini API"}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("reading gemini response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var apiErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &apiErr)
		msg := strings.TrimSpace(apiErr.Error.Message)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, &UpstreamError{Status: resp.StatusCode, Message: msg}
	}

	var parsed struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, &UpstreamError{Status: http.StatusBadGateway, Message: "invalid JSON envelope from Gemini"}
	}
	if len(parsed.Candidates) == 0 {
		return nil, &UpstreamError{Status: http.StatusBadGateway, Message: "Gemini returned no candidates"}
	}
	var payload string
	for _, part := range parsed.Candidates[0].Content.Parts {
		if part.Thought {
			continue
		}
		if t := strings.TrimSpace(part.Text); t != "" {
			payload = t
			break
		}
	}
	if payload == "" {
		reason := parsed.Candidates[0].FinishReason
		if reason == "" {
			reason = "empty response"
		}
		return nil, &UpstreamError{Status: http.StatusBadGateway, Message: "Gemini returned no text (" + reason + ")"}
	}
	payload = stripCodeFence(payload)

	var out struct {
		Seats []store.SeatCardsInput `json:"seats"`
	}
	if err := json.Unmarshal([]byte(payload), &out); err != nil {
		return nil, &UpstreamError{Status: http.StatusBadGateway, Message: "Gemini returned non-JSON structured output"}
	}
	return normalizeSeats(out.Seats, seats), nil
}

func stripCodeFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		s = s[nl+1:]
	}
	s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	return strings.TrimSpace(s)
}

func buildRequest(model, mimeType string, imageBytes []byte, seats []SeatPlayer) map[string]any {
	var leaderNames, wonderNames []string
	for _, c := range ttacards.All() {
		if c.Kind == ttacards.KindLeader {
			leaderNames = append(leaderNames, fmt.Sprintf("%s (Age %s: %s)", c.ID, c.Age, c.Name))
		} else {
			wonderNames = append(wonderNames, fmt.Sprintf("%s (Age %s: %s)", c.ID, c.Age, c.Name))
		}
	}
	var seatList []string
	for _, s := range seats {
		seatList = append(seatList, fmt.Sprintf("seat %d = %s", s.Seat, s.Player))
	}
	prompt := fmt.Sprintf(
		"Read this Through the Ages 'Online Game Results' (or 'Final Events') screenshot. "+
			"Match each player row to the seats (%s). "+
			"For each seat, list the circular leader portraits shown left-to-right using ONLY these exact leader IDs: %s. "+
			"List ALL wonder miniatures shown in that player's colored strip (including BOTH completed wonders AND unfinished wonders with construction cubes underneath them) using ONLY these exact wonder IDs: %s. "+
			"Omit any age where no leader or wonder is shown.",
		strings.Join(seatList, ", "),
		strings.Join(leaderNames, "; "),
		strings.Join(wonderNames, "; "),
	)
	return map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]any{
					{"text": prompt},
					{"inlineData": map[string]string{
						"mimeType": mimeType,
						"data":     base64.StdEncoding.EncodeToString(imageBytes),
					}},
				},
			},
		},
		"generationConfig": map[string]any{
			"thinkingConfig": map[string]any{
				"thinkingLevel": thinkingLevelFor(model),
			},
			"responseMimeType": "application/json",
			"responseSchema": map[string]any{
				"type": "OBJECT",
				"properties": map[string]any{
					"seats": map[string]any{
						"type": "ARRAY",
						"items": map[string]any{
							"type": "OBJECT",
							"properties": map[string]any{
								"seat": map[string]any{"type": "INTEGER"},
								"leaders": map[string]any{
									"type":  "ARRAY",
									"items": map[string]any{"type": "STRING"},
								},
								"wonders": map[string]any{
									"type":  "ARRAY",
									"items": map[string]any{"type": "STRING"},
								},
							},
							"required": []string{"seat", "leaders", "wonders"},
						},
					},
				},
				"required": []string{"seats"},
			},
		},
	}
}

// normalizeSeats keeps only known seats and drops invalid/duplicate card IDs so the UI form always gets valid state.
func normalizeSeats(got []store.SeatCardsInput, expected []SeatPlayer) []store.SeatCardsInput {
	bySeat := map[int]store.SeatCardsInput{}
	for _, s := range got {
		bySeat[s.Seat] = s
	}
	out := make([]store.SeatCardsInput, len(expected))
	for i, sp := range expected {
		raw := bySeat[sp.Seat]
		leaders := filterLeaders(raw.Leaders)
		wonders := filterWonders(raw.Wonders)
		out[i] = store.SeatCardsInput{Seat: sp.Seat, Leaders: leaders, Wonders: wonders}
	}
	return out
}

func filterLeaders(ids []string) []string {
	var valid []string
	seen := map[string]bool{}
	ages := map[ttacards.Age]bool{}
	for _, id := range ids {
		c, ok := ttacards.Lookup(id)
		if !ok || c.Kind != ttacards.KindLeader || seen[id] || ages[c.Age] {
			continue
		}
		seen[id] = true
		ages[c.Age] = true
		valid = append(valid, id)
	}
	clean, err := ttacards.ValidateLeaders(valid)
	if err != nil {
		return []string{}
	}
	return clean
}

func filterWonders(ids []string) []string {
	var valid []string
	seen := map[string]bool{}
	for _, id := range ids {
		c, ok := ttacards.Lookup(id)
		if !ok || c.Kind != ttacards.KindWonder || seen[id] {
			continue
		}
		seen[id] = true
		valid = append(valid, id)
	}
	clean, err := ttacards.ValidateWonders(valid)
	if err != nil {
		return []string{}
	}
	return clean
}
