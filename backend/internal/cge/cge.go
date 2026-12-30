// Package cge connects a player's CGE account: the authorization code flow with state and PKCE at CGE Account,
// asking for the player's login and their leave to be put into games, then reading the login and CGE's id for the
// player. The tokens are used once and not kept.
package cge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/oauth2"
)

// accountURL is CGE Account, used when Config leaves URL empty.
const accountURL = "https://account.czechgames.com"

// Config is the application registered with CGE, and where CGE sends players back.
type Config struct {
	ClientID, ClientSecret string
	// RedirectURL is the api's callback, as registered with the application: https, or http on 127.0.0.1.
	RedirectURL string
	// URL is CGE Account's when empty; a stub on 127.0.0.1 may stand in for it.
	URL string
}

// String keeps the client secret out of logs.
func (c Config) String() string {
	return fmt.Sprintf("cge.Config{ClientID: %s, RedirectURL: %s}", c.ClientID, c.RedirectURL)
}

// base is CGE Account's address for c: CGE's own when URL is empty, else a stub's on 127.0.0.1. Any other is refused.
func (c Config) base() (string, error) {
	if c.URL == "" || c.URL == accountURL {
		return accountURL, nil
	}
	if !strings.HasPrefix(c.URL, "http://127.0.0.1:") {
		return "", errors.New("cge: its URL must be CGE Account's, or a stub on 127.0.0.1")
	}
	return c.URL, nil
}

// Client starts connecting a CGE account and finishes it.
type Client struct {
	oauth oauth2.Config
	api   string
	http  *http.Client
}

// New returns a client for cfg, calling CGE through hc. It refuses a config without a client id, secret or
// redirect URL, a plain-http redirect URL off this machine, or a URL that is neither CGE's nor on this machine.
func New(cfg Config, hc *http.Client) (*Client, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("cge: the client id and secret are both needed")
	}
	if !strings.HasPrefix(cfg.RedirectURL, "https://") && !strings.HasPrefix(cfg.RedirectURL, "http://127.0.0.1:") {
		return nil, errors.New("cge: the redirect URL must be https, or http on 127.0.0.1")
	}
	base, err := cfg.base()
	if err != nil {
		return nil, err
	}
	return &Client{
		oauth: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Scopes:       []string{"profile", "games"},
			Endpoint: oauth2.Endpoint{
				AuthURL:   base + "/oauth/authorize",
				TokenURL:  base + "/oauth/token",
				AuthStyle: oauth2.AuthStyleInHeader,
			},
		},
		api:  base + "/api/v1",
		http: hc,
	}, nil
}

// AuthCodeURL is where to send a player to sign in at CGE, carrying state and the S256 challenge of verifier.
func (c *Client) AuthCodeURL(state, verifier string) string {
	return c.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

// expansion is CGE's name for Through the Ages: New Leaders & Wonders.
const expansion = "tta2"

// Account is who signed in at CGE: its id for the player (32 lowercase hexadecimal characters, the application's own
// for that player), their login, and whether they own the New Leaders & Wonders expansion, nil when CGE does not say.
type Account struct {
	ID, Login     string
	OwnsExpansion *bool
}

// Login exchanges the code CGE sent back, with the verifier its challenge came from, and returns who signed in.
// Another kind of id, no login, one over 100 characters or one with a control character is an error.
func (c *Client) Login(ctx context.Context, code, verifier string) (Account, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c.http)
	tok, err := c.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Account{}, fmt.Errorf("cge: exchanging the code: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.api+"/me", nil)
	if err != nil {
		return Account{}, fmt.Errorf("cge: asking who signed in: %w", err)
	}
	tok.SetAuthHeader(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return Account{}, fmt.Errorf("cge: asking who signed in: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Account{}, fmt.Errorf("cge: asking who signed in: status %d", resp.StatusCode)
	}
	var me struct {
		ID    string `json:"id"`
		Login string `json:"login"`
		// Expansions is nil when the player has not allowed us to put them into games.
		Expansions *[]string `json:"expansions"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&me); err != nil {
		return Account{}, fmt.Errorf("cge: reading who signed in: %w", err)
	}
	if me.Login == "" || utf8.RuneCountInString(me.Login) > 100 || strings.ContainsFunc(me.Login, unicode.IsControl) {
		return Account{}, errors.New("cge: the account has no usable login")
	}
	if !isPlayerID(me.ID) {
		return Account{}, errors.New("cge: the account has no usable id")
	}
	who := Account{ID: me.ID, Login: me.Login}
	if me.Expansions != nil {
		owns := slices.Contains(*me.Expansions, expansion)
		who.OwnsExpansion = &owns
	}
	return who, nil
}

// isPlayerID reports whether id is 32 lowercase hexadecimal characters, as CGE's id for a player is.
func isPlayerID(id string) bool {
	return len(id) == 32 && !strings.ContainsFunc(id, func(r rune) bool { return !strings.ContainsRune("0123456789abcdef", r) })
}
