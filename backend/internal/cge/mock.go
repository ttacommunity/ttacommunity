// In-memory CGE GamesClient mock for local development and tests.
package cge

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// MockClient simulates CGE game creation, launching and result polling in memory.
type MockClient struct {
	mu      sync.Mutex
	now     func() time.Time
	seq     int
	byCode  map[string]ManagedGame
	byRef   map[string]string
	blocked map[string]string
	changed map[string]time.Time
	failing map[string][]error
	prefix  string
}

// NewMockClient returns an empty MockClient using the provided clock (or time.Now).
func NewMockClient(now func() time.Time) *MockClient {
	if now == nil {
		now = time.Now
	}
	return &MockClient{
		now:     now,
		byCode:  make(map[string]ManagedGame),
		byRef:   make(map[string]string),
		blocked: make(map[string]string),
		changed: make(map[string]time.Time),
		failing: make(map[string][]error),
	}
}

// CodePrefix starts the codes of the games made after it with prefix, so mocks sharing a database make distinct
// codes.
func (m *MockClient) CodePrefix(prefix string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prefix = strings.ToUpper(prefix)
}

// FailNext makes the next call of op ("create", "start", "cancel" or "list") return err instead of acting.
func (m *MockClient) FailNext(op string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failing[op] = append(m.failing[op], err)
}

// failed takes the error the next call of op is to return, nil when it is to act. The caller holds the lock.
func (m *MockClient) failed(op string) error {
	queue := m.failing[op]
	if len(queue) == 0 {
		return nil
	}
	m.failing[op] = queue[1:]
	return queue[0]
}

// BlockPlayer causes CreateGame to reject requests including login with the given CGE error code
// (for example "player_not_linked" or "expansion_missing").
func (m *MockClient) BlockPlayer(login, code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.blocked[login] = code
}

// CreateGame creates a prepared mock game, deduplicating retries by Reference.
func (m *MockClient) CreateGame(_ context.Context, req CreateGameRequest) (ManagedGame, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.failed("create"); err != nil {
		return ManagedGame{}, err
	}
	if req.Reference != "" {
		if code, ok := m.byRef[req.Reference]; ok {
			return cloneGame(m.byCode[code]), nil
		}
	}
	if len(req.Players) < 2 || len(req.Players) > 4 {
		return ManagedGame{}, &APIError{Status: http.StatusBadRequest, Code: "invalid_request", Message: "players must have 2 to 4 logins"}
	}
	for _, login := range req.Players {
		if code, bad := m.blocked[login]; bad {
			return ManagedGame{}, &APIError{Status: http.StatusUnprocessableEntity, Code: code, Message: login}
		}
	}

	m.seq++
	code := fmt.Sprintf("%sMOCK%04d", m.prefix, m.seq)
	players := make([]ManagedGamePlayer, len(req.Players))
	for i, login := range req.Players {
		players[i] = ManagedGamePlayer{Seat: i + 1, Player: Player{Login: login}}
	}
	g := ManagedGame{
		Code:      code,
		Reference: req.Reference,
		Name:      req.Name,
		State:     "prepared",
		Settings: ManagedGameSettings{
			Speed:                req.Speed,
			CardSet:              req.CardSet,
			Rules:                req.Rules,
			CustomReserveSeconds: req.CustomReserveSeconds,
		},
		CreatedAt: m.now().UTC(),
		Players:   players,
	}
	m.byCode[code] = g
	m.changed[code] = g.CreatedAt
	if req.Reference != "" {
		m.byRef[req.Reference] = code
	}
	return cloneGame(g), nil
}

// StartGame transitions a prepared mock game to running.
func (m *MockClient) StartGame(_ context.Context, code string) (ManagedGame, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.failed("start"); err != nil {
		return ManagedGame{}, err
	}
	key := strings.ToUpper(strings.TrimSpace(code))
	g, ok := m.byCode[key]
	if !ok {
		return ManagedGame{}, &APIError{Status: http.StatusNotFound, Code: "not_found", Message: "Game not found."}
	}
	if g.State != "prepared" {
		return ManagedGame{}, &APIError{Status: http.StatusConflict, Code: "invalid_state", Message: "Game is not prepared."}
	}
	started := m.now().UTC()
	g.State = "running"
	g.StartedAt = &started
	age := "A"
	g.Age = &age
	m.byCode[key] = g
	m.changed[key] = started
	return cloneGame(g), nil
}

// CancelGame cancels a prepared or running mock game.
func (m *MockClient) CancelGame(_ context.Context, code string) (ManagedGame, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.failed("cancel"); err != nil {
		return ManagedGame{}, err
	}
	key := strings.ToUpper(strings.TrimSpace(code))
	g, ok := m.byCode[key]
	if !ok {
		return ManagedGame{}, &APIError{Status: http.StatusNotFound, Code: "not_found", Message: "Game not found."}
	}
	if g.State != "prepared" && g.State != "running" {
		return ManagedGame{}, &APIError{Status: http.StatusConflict, Code: "invalid_state", Message: "Game is finished or cancelled."}
	}
	g.State = "cancelled"
	m.byCode[key] = g
	m.changed[key] = m.now().UTC()
	return cloneGame(g), nil
}

// ListGames returns the mock games changed at or after since, newest first by creation.
func (m *MockClient) ListGames(_ context.Context, since time.Time) ([]ManagedGame, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.failed("list"); err != nil {
		return nil, err
	}
	var games []ManagedGame
	for code, g := range m.byCode {
		if !m.changed[code].Before(since) {
			games = append(games, cloneGame(g))
		}
	}
	slices.SortFunc(games, func(a, b ManagedGame) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.Code, a.Code))
	})
	return games, nil
}

// Codes returns the codes of every mock game, in order.
func (m *MockClient) Codes() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Sorted(maps.Keys(m.byCode))
}

// GetGame returns the current mock game state.
func (m *MockClient) GetGame(_ context.Context, code string) (ManagedGame, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := strings.ToUpper(strings.TrimSpace(code))
	g, ok := m.byCode[key]
	if !ok {
		return ManagedGame{}, &APIError{Status: http.StatusNotFound, Code: "not_found", Message: "Game not found."}
	}
	return cloneGame(g), nil
}

// FinishGame records final player results on a mock game for testing result polling.
func (m *MockClient) FinishGame(code string, players []ManagedGamePlayer) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := strings.ToUpper(strings.TrimSpace(code))
	g, ok := m.byCode[key]
	if !ok {
		return &APIError{Status: http.StatusNotFound, Code: "not_found", Message: "Game not found."}
	}
	finished := m.now().UTC()
	g.State = "finished"
	g.FinishedAt = &finished
	age := "IV"
	g.Age = &age
	g.Players = append([]ManagedGamePlayer(nil), players...)
	m.byCode[key] = g
	m.changed[key] = finished
	return nil
}

func cloneGame(g ManagedGame) ManagedGame {
	g.Players = append([]ManagedGamePlayer(nil), g.Players...)
	return g
}
