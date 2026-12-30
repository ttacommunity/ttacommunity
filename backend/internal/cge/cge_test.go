package cge_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/oauthtest"
)

const callback = "https://api.example.test/v1/auth/cge/callback"

// stub is a CGE Account that accepts one code and verifier from the test's client, which must name itself by HTTP
// Basic, and answers /api/v1/me with me.
func stub(t *testing.T, me any, meStatus int) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	want := map[string]string{"grant_type": "authorization_code", "code": "good-code", "code_verifier": "the-verifier", "redirect_uri": callback}
	token := oauthtest.TokenHandler(t, want, func() any {
		return map[string]any{"access_token": "access-1", "token_type": "Bearer", "expires_in": 900, "refresh_token": "refresh-1"}
	})
	mux.HandleFunc("POST /oauth/token", func(w http.ResponseWriter, r *http.Request) {
		if id, secret, ok := r.BasicAuth(); !ok || id != "test-client" || secret != "test-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		token(w, r)
	})
	mux.HandleFunc("GET /api/v1/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access-1" || meStatus != http.StatusOK {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(me)
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func client(t *testing.T, s *httptest.Server) *cge.Client {
	t.Helper()
	c, err := cge.New(cge.Config{ClientID: "test-client", ClientSecret: "test-secret", RedirectURL: callback, URL: s.URL}, s.Client())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestTheAuthorizeURLAsksForTheLoginAndGamesWithStateAndPKCE(t *testing.T) {
	c := client(t, stub(t, nil, http.StatusOK))
	u, err := url.Parse(c.AuthCodeURL("the-state", "the-verifier"))
	if err != nil {
		t.Fatalf("AuthCodeURL is not a URL: %v", err)
	}
	if !strings.HasSuffix(u.Path, "/oauth/authorize") {
		t.Errorf("AuthCodeURL's path = %q, want /oauth/authorize", u.Path)
	}
	sum := sha256.Sum256([]byte("the-verifier"))
	want := map[string]string{
		"client_id": "test-client", "redirect_uri": callback, "response_type": "code", "scope": "profile games",
		"state": "the-state", "code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256",
	}
	for k, v := range want {
		if got := u.Query().Get(k); got != v {
			t.Errorf("AuthCodeURL's %s = %q, want %q", k, got, v)
		}
	}
}

func TestLoginIsWhoSignedIn(t *testing.T) {
	const id = "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35"
	tests := []struct {
		name           string
		code, verifier string
		me             any
		meStatus       int
		wantID, want   string
		wantErr        bool
	}{
		{"the code and verifier CGE expects", "good-code", "the-verifier", map[string]any{"id": id, "login": "Player"}, http.StatusOK, id, "Player", false},
		{"another code", "bad-code", "the-verifier", map[string]any{"id": id, "login": "Player"}, http.StatusOK, "", "", true},
		{"another verifier", "good-code", "other-verifier", map[string]any{"id": id, "login": "Player"}, http.StatusOK, "", "", true},
		{"CGE refuses the token", "good-code", "the-verifier", map[string]any{"id": id, "login": "Player"}, http.StatusUnauthorized, "", "", true},
		{"no login", "good-code", "the-verifier", map[string]any{"id": id, "login": ""}, http.StatusOK, "", "", true},
		{"a login that is no string", "good-code", "the-verifier", map[string]any{"id": id, "login": 7}, http.StatusOK, "", "", true},
		{"a login over 100 characters", "good-code", "the-verifier", map[string]any{"id": id, "login": strings.Repeat("x", 101)}, http.StatusOK, "", "", true},
		{"a login with a line break", "good-code", "the-verifier", map[string]any{"id": id, "login": "Play\ner"}, http.StatusOK, "", "", true},
		{"no id", "good-code", "the-verifier", map[string]any{"login": "Player"}, http.StatusOK, "", "", true},
		{"a numeric id", "good-code", "the-verifier", map[string]any{"id": 501, "login": "Player"}, http.StatusOK, "", "", true},
		{"an id of 31 characters", "good-code", "the-verifier", map[string]any{"id": id[1:], "login": "Player"}, http.StatusOK, "", "", true},
		{"an id in capitals", "good-code", "the-verifier", map[string]any{"id": strings.ToUpper(id), "login": "Player"}, http.StatusOK, "", "", true},
		{"an id that is not hexadecimal", "good-code", "the-verifier", map[string]any{"id": "g" + id[1:], "login": "Player"}, http.StatusOK, "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := client(t, stub(t, tt.me, tt.meStatus)).Login(context.Background(), tt.code, tt.verifier)
			if got.ID != tt.wantID || got.Login != tt.want || (err != nil) != tt.wantErr {
				t.Errorf("Login = %q, %q, %v; want %q, %q, error %v", got.ID, got.Login, err, tt.wantID, tt.want, tt.wantErr)
			}
		})
	}
}

func TestLoginSaysWhetherThePlayerOwnsTheExpansion(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name       string
		expansions any
		want       *bool
	}{
		{"it is listed", []string{"tta2"}, &yes},
		{"it is listed among others", []string{"another", "tta2"}, &yes},
		{"none is", []string{}, &no},
		{"only another is", []string{"another"}, &no},
		{"CGE does not say", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			me := map[string]any{"id": "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35", "login": "Player", "expansions": tt.expansions}
			got, err := client(t, stub(t, me, http.StatusOK)).Login(context.Background(), "good-code", "the-verifier")
			if err != nil || !reflect.DeepEqual(got.OwnsExpansion, tt.want) {
				t.Errorf("Login's OwnsExpansion for %v = %s, %v; want %s", tt.expansions, said(got.OwnsExpansion), err, said(tt.want))
			}
		})
	}
}

// said is an answer that may be missing, for a failure message.
func said(b *bool) string {
	if b == nil {
		return "unknown"
	}
	return strconv.FormatBool(*b)
}

func TestNewRefusesAConfigThatCouldLeakTheSecret(t *testing.T) {
	good := cge.Config{ClientID: "test-client", ClientSecret: "test-secret", RedirectURL: callback}
	tests := []struct {
		name   string
		change func(*cge.Config)
		ok     bool
	}{
		{"CGE's own address", func(*cge.Config) {}, true},
		{"a stub on this machine", func(c *cge.Config) { c.URL = "http://127.0.0.1:9000" }, true},
		{"a callback on this machine", func(c *cge.Config) { c.RedirectURL = "http://127.0.0.1:8080/v1/auth/cge/callback" }, true},
		{"no client id", func(c *cge.Config) { c.ClientID = "" }, false},
		{"no client secret", func(c *cge.Config) { c.ClientSecret = "" }, false},
		{"a plain-http callback elsewhere", func(c *cge.Config) { c.RedirectURL = "http://api.example.test/v1/auth/cge/callback" }, false},
		{"another site as CGE", func(c *cge.Config) { c.URL = "https://account.czechgames.com.example.test" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := good
			tt.change(&cfg)
			if _, err := cge.New(cfg, http.DefaultClient); (err == nil) != tt.ok {
				t.Errorf("New = %v, want accepted %v", err, tt.ok)
			}
		})
	}
}

func TestConfigKeepsTheSecretOutOfLogs(t *testing.T) {
	cfg := cge.Config{ClientID: "test-client", ClientSecret: "test-secret", RedirectURL: callback}
	if s := cfg.String(); strings.Contains(s, "test-secret") {
		t.Errorf("Config.String() = %q, which shows the secret", s)
	}
}
