package httpapi

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func TestMyPushDevicesNamesEachByItsServiceAndMarksThisOne(t *testing.T) {
	added := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	ds := []store.MyPushDevice{
		{ID: 1, Endpoint: "https://fcm.googleapis.com/fcm/send/abc", AddedAt: added},
		{ID: 2, Endpoint: "https://updates.push.services.mozilla.com/wpush/v2/def", AddedAt: added},
		{ID: 3, Endpoint: "https://push.example/ghi", AddedAt: added},
	}
	tests := []struct {
		name string
		here string
		want []string
	}{
		{"asked from the first device", "https://fcm.googleapis.com/fcm/send/abc", []string{"1 google here", "2 mozilla"}},
		{"asked from a device not listed", "https://web.push.apple.com/zzz", []string{"1 google", "2 mozilla"}},
		{"asked with no endpoint", "", []string{"1 google", "2 mozilla"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, d := range myPushDevices(ds, tt.here).Devices {
				line := string(rune('0'+d.Id)) + " " + string(d.Service)
				if d.Here {
					line += " here"
				}
				got = append(got, line)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("devices = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewsPushAndDeviceRoutesAnswerTheStore(t *testing.T) {
	tests := []struct {
		name, method, path, body string
		err                      error
		want                     int
	}{
		{"listing devices", http.MethodGet, "/v1/me/push/devices", "", nil, http.StatusOK},
		{"listing devices signed out", http.MethodGet, "/v1/me/push/devices", "", store.ErrNoSession, http.StatusUnauthorized},
		{"listing devices unlinked", http.MethodGet, "/v1/me/push/devices", "", store.ErrNotLinked, http.StatusForbidden},
		{"removing a device", http.MethodDelete, "/v1/me/push/devices/4", "", nil, http.StatusNoContent},
		{"removing a device not theirs", http.MethodDelete, "/v1/me/push/devices/4", "", store.ErrNoPushDevice, http.StatusNotFound},
		{"reading the news choice", http.MethodGet, "/v1/me/push/news", "", nil, http.StatusOK},
		{"reading the news choice unlinked", http.MethodGet, "/v1/me/push/news", "", store.ErrNotLinked, http.StatusForbidden},
		{"turning news on", http.MethodPut, "/v1/me/push/news", `{"on":true}`, nil, http.StatusNoContent},
		{"turning news on signed out", http.MethodPut, "/v1/me/push/news", `{"on":true}`, store.ErrNoSession, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			f.pulseErr = tt.err
			rec := playerDo(t, f, tt.method, tt.path, siteOrigin, tt.body, sessionFor(f, "token", store.Account{ID: 7}))
			if rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
		})
	}
}

func TestNewsPushRefusesARequestWithNoChoice(t *testing.T) {
	f := newFakeSignIns()
	rec := playerDo(t, f, http.MethodPut, "/v1/me/push/news", siteOrigin, "", sessionFor(f, "token", store.Account{ID: 7}))
	if rec.Code != http.StatusBadRequest || f.pulsePushCalls != 0 {
		t.Errorf("PUT /v1/me/push/news with no body = %d with %d store calls, want 400 and the store never asked", rec.Code, f.pulsePushCalls)
	}
}
