// Package oauthtest stubs an OAuth2 provider's token endpoint, for the tests of the sign-in clients.
package oauthtest

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TokenHandler returns a token endpoint that answers a request whose form has every value in want with
// answer's JSON, and any other with 400 invalid_grant, as providers do.
func TokenHandler(t testing.TB, want map[string]string, answer func() any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("token request form: %v", err)
		}
		for k, v := range want {
			if r.PostForm.Get(k) != v {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(answer())
	}
}
