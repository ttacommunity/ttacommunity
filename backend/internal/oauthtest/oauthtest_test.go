package oauthtest_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ttacommunity/backend/internal/oauthtest"
)

func TestTokenHandlerAnswersOnlyTheFormItWants(t *testing.T) {
	want := map[string]string{"code": "good-code", "client_id": "100000000000000099"}
	tests := []struct {
		name     string
		form     url.Values
		wantCode int
		wantBody string
	}{
		{"the form it wants", url.Values{"code": {"good-code"}, "client_id": {"100000000000000099"}, "extra": {"x"}}, http.StatusOK, `{"access_token":"access-1"}`},
		{"a wrong value", url.Values{"code": {"bad-code"}, "client_id": {"100000000000000099"}}, http.StatusBadRequest, `{"error":"invalid_grant"}`},
		{"a missing value", url.Values{"code": {"good-code"}}, http.StatusBadRequest, `{"error":"invalid_grant"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := oauthtest.TokenHandler(t, want, func() any { return map[string]string{"access_token": "access-1"} })
			req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(tt.form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			h(rec, req)
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != tt.wantCode || got != tt.wantBody {
				t.Errorf("token request with %v = %d %s, want %d %s", tt.form, rec.Code, got, tt.wantCode, tt.wantBody)
			}
		})
	}
}
