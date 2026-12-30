package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// The fake's CGE: good-code is the player whose login is Player_One and whose id is cgePlayerOne, and only with the
// verifier its last authorize URL carried.
const cgePlayerOne = "3f9a0c5e1b7d42a8c6e0f19d2b4a7c35"

func (f *fakeSignIns) CGEReady() bool { return !f.cgeOff }

func (f *fakeSignIns) PulseGames() bool { return !f.pulseOff }

func (f *fakeSignIns) CGEAuthURL(state, verifier string) string {
	f.verifier = verifier
	return "https://cge.example/oauth/authorize?state=" + url.QueryEscape(state)
}

func (f *fakeSignIns) CGELogin(_ context.Context, code, verifier string) (cge.Account, error) {
	f.cgeAsked++
	if verifier != f.verifier || code != "good-code" {
		return cge.Account{}, errors.New("invalid_grant")
	}
	owns := true
	return cge.Account{ID: cgePlayerOne, Login: "Player_One", OwnsExpansion: &owns}, nil
}

// startedCGE opens /v1/auth/cge with query and returns the flow cookie and the state sent to CGE.
func startedCGE(t *testing.T, f *fakeSignIns, query string) (*http.Cookie, string) {
	t.Helper()
	rec := playerDo(t, f, http.MethodGet, "/v1/auth/cge?"+query, "", "")
	to, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil || to.Host != "cge.example" {
		t.Fatalf("starting with CGE = %d to %q, want 302 to CGE", rec.Code, rec.Header().Get("Location"))
	}
	flow := cookieNamed(rec, flowCookie)
	if flow == nil || !flow.HttpOnly || !flow.Secure || flow.SameSite != http.SameSiteLaxMode || flow.Path != "/v1/auth/cge" || flow.MaxAge <= 0 {
		t.Fatalf("flow cookie = %+v, want HttpOnly, Secure, Lax, on /v1/auth/cge, short-lived", flow)
	}
	return &http.Cookie{Name: flowCookie, Value: flow.Value}, to.Query().Get("state")
}

func TestConnectingACGEAccountFromTheAccountPage(t *testing.T) {
	tests := []struct {
		name     string
		account  int64
		signedIn bool
		state    string // "" for the state CGE was sent
		query    string
		want     string
		added    bool
	}{
		{"signed in", 7, true, "", "code=good-code", "/account/?signin=added&way=cge", true},
		{"a CGE account with an account of its own", 10, true, "", "code=good-code", "/account/?signin=taken&way=cge", false},
		{"an account with another CGE account", 9, true, "", "code=good-code", "/account/?signin=has-kind&way=cge", false},
		{"its member is another account's", 11, true, "", "code=good-code", "/account/?signin=name-linked&way=cge", false},
		{"the account is another member's", 12, true, "", "code=good-code", "/account/?signin=other-member&way=cge", false},
		{"signed out meanwhile", 7, false, "", "code=good-code", "/account/?signin=failed&way=cge", false},
		{"another state", 7, true, "another", "code=good-code", "/account/?signin=failed", false},
		{"declined at CGE", 7, true, "", "error=access_denied", "/account/?signin=failed", false},
		{"a code CGE refuses", 7, true, "", "code=bad-code", "/account/?signin=failed", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			flow, state := startedCGE(t, f, "add=true")
			if tt.state != "" {
				state = tt.state
			}
			cookies := []*http.Cookie{flow}
			if tt.signedIn {
				cookies = append(cookies, sessionFor(f, "token", store.Account{ID: tt.account, Provider: "discord"}))
			}
			rec := playerDo(t, f, http.MethodGet, "/v1/auth/cge/callback?state="+url.QueryEscape(state)+"&"+tt.query, "", "", cookies...)
			if got := rec.Header().Get("Location"); rec.Code != http.StatusFound || got != siteOrigin+tt.want {
				t.Errorf("callback = %d to %q, want 302 to %q", rec.Code, got, siteOrigin+tt.want)
			}
			wantNote := ""
			if tt.added {
				wantNote = "add cge Player_One as " + cgePlayerOne
			}
			if got := strings.Join(f.notes, "|"); got != wantNote {
				t.Errorf("changes = %q, want %q", got, wantNote)
			}
			if len(f.signedIn) != 0 || cookieNamed(rec, sessionCookie) != nil {
				t.Errorf("connecting signed in %+v with a new session cookie, want neither", f.signedIn)
			}
		})
	}
}

func TestSigningInWithCGEIsKeyedByCGEsIDForThePlayer(t *testing.T) {
	f := newFakeSignIns()
	flow, state := startedCGE(t, f, "")
	rec := playerDo(t, f, http.MethodGet, "/v1/auth/cge/callback?code=good-code&state="+url.QueryEscape(state), "", "", flow)
	owns := true
	want := []store.Identity{{Provider: "cge", Subject: cgePlayerOne, Username: "Player_One", OwnsExpansion: &owns}}
	if !reflect.DeepEqual(f.signedIn, want) || cookieNamed(rec, sessionCookie) == nil {
		t.Errorf("signed in %+v with session cookie %v, want %+v and a session", f.signedIn, cookieNamed(rec, sessionCookie), want)
	}
}

func TestCGERefusesWhenNotSetUp(t *testing.T) {
	f := newFakeSignIns()
	f.cgeOff = true
	for _, path := range []string{"/v1/auth/cge?add=true", "/v1/auth/cge/callback?code=good-code&state=x"} {
		if rec := playerDo(t, f, http.MethodGet, path, "", ""); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET %s with CGE not set up = %d, want 503", path, rec.Code)
		}
	}
}

func TestMeSaysWhetherACGEAccountCanBeConnected(t *testing.T) {
	for _, off := range []bool{false, true} {
		f := newFakeSignIns()
		f.cgeOff = off
		rec := playerDo(t, f, http.MethodGet, "/v1/me", siteOrigin, "", sessionFor(f, "token", store.Account{ID: 7, Provider: "discord"}))
		want := "true"
		if off {
			want = "false"
		}
		wantJSON(t, rec.Body.Bytes(), "cge_ready", want)
	}
}
