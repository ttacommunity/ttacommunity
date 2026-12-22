// Games API client for creating, starting and polling Through the Ages games.
package cge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// maxGamePages bounds a list of games: 500 a page.
	maxGamePages = 20
	// DefaultBaseURL is the production CGE Account host.
	DefaultBaseURL = "https://account.czechgames.com"
	// ScopeGamesManage is the OAuth 2 application scope required to create, start and read games.
	ScopeGamesManage = "games:manage"

	tokenRefreshSkew = 30 * time.Second
	maxResponseBytes = 1 << 20
)

// Credentials holds the application's OAuth 2 client credentials.
// Its String method redacts ClientSecret so credentials cannot leak into logs.
type Credentials struct {
	ClientID     string
	ClientSecret string
}

// String returns a redacted representation of the credentials.
func (c Credentials) String() string {
	return fmt.Sprintf("cge.Credentials{ClientID:%q, ClientSecret:[REDACTED]}", c.ClientID)
}

// ManagedGameSettings describes a TTA game's speed, card set, rules and optional custom reserve.
type ManagedGameSettings struct {
	Speed                string `json:"speed"`
	CardSet              string `json:"card_set"`
	Rules                string `json:"rules"`
	CustomReserveSeconds *int   `json:"custom_reserve_seconds,omitempty"`
}

// CreateGameRequest is the payload for POST /api/v1/games.
type CreateGameRequest struct {
	Players              []string `json:"players"`
	Speed                string   `json:"speed"`
	CardSet              string   `json:"card_set"`
	Rules                string   `json:"rules"`
	CustomReserveSeconds *int     `json:"custom_reserve_seconds,omitempty"`
	Name                 string   `json:"name,omitempty"`
	Reference            string   `json:"reference,omitempty"`
}

// ManagedGamePlayer is one seated participant in a CGE managed game response.
type ManagedGamePlayer struct {
	Seat     int     `json:"seat"`
	Player   Player  `json:"player"`
	Result   *string `json:"result"`
	Standing *int    `json:"standing"`
	Score    *int    `json:"score"`
}

// ManagedGame is the resource returned by POST /games, POST /games/{code}/start and GET /games/{code}.
type ManagedGame struct {
	Code       string              `json:"code"`
	Reference  string              `json:"reference"`
	Name       string              `json:"name"`
	State      string              `json:"state"`
	Settings   ManagedGameSettings `json:"settings"`
	CreatedAt  time.Time           `json:"created_at"`
	StartedAt  *time.Time          `json:"started_at"`
	FinishedAt *time.Time          `json:"finished_at"`
	// Age is how far the game got (A, I, II, III, IV), nil while it is prepared.
	Age     *string             `json:"age"`
	Players []ManagedGamePlayer `json:"players"`
}

// APIError represents an error response returned by the CGE Account API.
type APIError struct {
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
}

// Error formats the CGE API error for logging and diagnostics.
func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("cge api %d %s: %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("cge api %d: %s", e.Status, e.Message)
}

// GamesClient is the narrow interface Pulse uses to create, start and poll CGE games.
type GamesClient interface {
	CreateGame(ctx context.Context, req CreateGameRequest) (ManagedGame, error)
	StartGame(ctx context.Context, code string) (ManagedGame, error)
	CancelGame(ctx context.Context, code string) (ManagedGame, error)
	ListGames(ctx context.Context, since time.Time) ([]ManagedGame, error)
}

// GamesConfig configures an HTTPClient for the CGE Account API games endpoints.
type GamesConfig struct {
	BaseURL     string
	Credentials Credentials
	HTTPClient  *http.Client
	Now         func() time.Time
}

// HTTPClient calls the CGE Account API using OAuth 2 client_credentials tokens.
type HTTPClient struct {
	baseURL    string
	creds      Credentials
	httpClient *http.Client
	now        func() time.Time

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
}

// NewHTTPClient constructs an HTTPClient with sensible defaults for BaseURL, HTTPClient and clock.
func NewHTTPClient(cfg GamesConfig) *HTTPClient {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &HTTPClient{
		baseURL:    base,
		creds:      cfg.Credentials,
		httpClient: hc,
		now:        now,
	}
}

// CreateGame calls POST /api/v1/games to create a prepared game.
func (c *HTTPClient) CreateGame(ctx context.Context, req CreateGameRequest) (ManagedGame, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return ManagedGame{}, fmt.Errorf("marshal create game: %w", err)
	}
	var out ManagedGame
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/games", body, &out); err != nil {
		return ManagedGame{}, err
	}
	return out, nil
}

// StartGame calls POST /api/v1/games/{code}/start to launch a prepared game.
func (c *HTTPClient) StartGame(ctx context.Context, code string) (ManagedGame, error) {
	var out ManagedGame
	path := "/api/v1/games/" + url.PathEscape(strings.ToUpper(strings.TrimSpace(code))) + "/start"
	if err := c.doJSON(ctx, http.MethodPost, path, nil, &out); err != nil {
		return ManagedGame{}, err
	}
	return out, nil
}

// GetGame calls GET /api/v1/games/{code} to fetch a game's current state and results.
func (c *HTTPClient) GetGame(ctx context.Context, code string) (ManagedGame, error) {
	var out ManagedGame
	path := "/api/v1/games/" + url.PathEscape(strings.ToUpper(strings.TrimSpace(code)))
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return ManagedGame{}, err
	}
	return out, nil
}

// CancelGame calls POST /api/v1/games/{code}/cancel: a prepared or running game ends, without results.
func (c *HTTPClient) CancelGame(ctx context.Context, code string) (ManagedGame, error) {
	var out ManagedGame
	path := "/api/v1/games/" + url.PathEscape(strings.ToUpper(strings.TrimSpace(code))) + "/cancel"
	if err := c.doJSON(ctx, http.MethodPost, path, nil, &out); err != nil {
		return ManagedGame{}, err
	}
	return out, nil
}

// ListGames calls GET /api/v1/games for the application's games changed at or after since, reading every page:
// those created, started, finished or cancelled since, and the running ones in which a player moved.
func (c *HTTPClient) ListGames(ctx context.Context, since time.Time) ([]ManagedGame, error) {
	var games []ManagedGame
	query := url.Values{"changed_since": {since.UTC().Format(time.RFC3339)}, "limit": {"500"}}
	for range maxGamePages {
		var page struct {
			Data      []ManagedGame `json:"data"`
			NextAfter *string       `json:"next_after"`
		}
		if err := c.doJSON(ctx, http.MethodGet, "/api/v1/games?"+query.Encode(), nil, &page); err != nil {
			return nil, err
		}
		games = append(games, page.Data...)
		if page.NextAfter == nil || *page.NextAfter == "" {
			return games, nil
		}
		query.Set("after", *page.NextAfter)
	}
	return nil, errors.New("cge: the list of games has more pages than we read")
}

func (c *HTTPClient) doJSON(ctx context.Context, method, path string, body []byte, out any) error {
	tok, err := c.token(ctx)
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("build cge request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("cge %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read cge response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return parseAPIError(resp.StatusCode, resp.Header.Get("Retry-After"), raw)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode cge response: %w", err)
		}
	}
	return nil
}

func (c *HTTPClient) token(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.accessToken != "" && c.now().Before(c.tokenExpiry.Add(-tokenRefreshSkew)) {
		return c.accessToken, nil
	}
	form := url.Values{
		"grant_type": {"client_credentials"},
		"scope":      {ScopeGamesManage},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("build cge token request: %w", err)
	}
	req.SetBasicAuth(c.creds.ClientID, c.creds.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("cge token request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", fmt.Errorf("read cge token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", parseTokenError(resp.StatusCode, raw)
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("decode cge token response: %w", err)
	}
	if payload.AccessToken == "" {
		return "", fmt.Errorf("cge token response missing access_token")
	}
	c.accessToken = payload.AccessToken
	c.tokenExpiry = c.now().Add(time.Duration(payload.ExpiresIn) * time.Second)
	return c.accessToken, nil
}

func parseAPIError(status int, retryAfter string, raw []byte) error {
	apiErr := &APIError{Status: status}
	if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
		apiErr.RetryAfter = time.Duration(secs) * time.Second
	}
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Error.Code != "" {
		apiErr.Code = envelope.Error.Code
		apiErr.Message = envelope.Error.Message
	} else {
		apiErr.Message = strings.TrimSpace(string(raw))
	}
	return apiErr
}

func parseTokenError(status int, raw []byte) error {
	apiErr := &APIError{Status: status}
	var payload struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(raw, &payload); err == nil && payload.Error != "" {
		apiErr.Code = payload.Error
		apiErr.Message = payload.ErrorDescription
	} else {
		apiErr.Message = strings.TrimSpace(string(raw))
	}
	return apiErr
}
