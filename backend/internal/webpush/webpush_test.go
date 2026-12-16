package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEncryptAndSendWebPush(t *testing.T) {
	// Generate a test VAPID P-256 keypair and a test subscriber keypair.
	vapidPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("vapid key: %v", err)
	}
	subPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("sub key: %v", err)
	}
	authSecret := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, authSecret); err != nil {
		t.Fatalf("auth secret: %v", err)
	}
	sub := Subscription{
		P256DH: base64.RawURLEncoding.EncodeToString(subPriv.PublicKey().Bytes()),
		Auth:   base64.RawURLEncoding.EncodeToString(authSecret),
	}

	var gotAuth, gotEnc string
	var gotBody []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotEnc = r.Header.Get("Content-Encoding")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	sub.Endpoint = srv.URL + "/push/test"

	sender, err := NewSender(Config{
		PublicKey:  base64.RawURLEncoding.EncodeToString(vapidPriv.PublicKey().Bytes()),
		PrivateKey: base64.RawURLEncoding.EncodeToString(vapidPriv.Bytes()),
		Subject:    "mailto:test@example.com",
		HTTPClient: srv.Client(),
		Now:        func() time.Time { return time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("NewSender: %v", err)
	}
	sender.allow = anyHost

	wantPayload := `{"title":"TTA Pulse Ready-Check","url":"/pulse/"}`
	if err := sender.Send(context.Background(), sub, []byte(wantPayload), 120); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotEnc != "aes128gcm" {
		t.Errorf("Content-Encoding = %q, want aes128gcm", gotEnc)
	}
	if !strings.HasPrefix(gotAuth, "vapid t=") || !strings.Contains(gotAuth, ", k="+sender.PublicKey()) {
		t.Errorf("Authorization = %q, want vapid t=..., k=...", gotAuth)
	}

	// Verify RFC 8291 decryption on the subscriber side.
	salt := gotBody[0:16]
	idLen := int(gotBody[20])
	asPubBytes := gotBody[21 : 21+idLen]
	ciphertext := gotBody[21+idLen:]
	asPub, err := ecdh.P256().NewPublicKey(asPubBytes)
	if err != nil {
		t.Fatalf("parse asPub: %v", err)
	}
	shared, err := subPriv.ECDH(asPub)
	if err != nil {
		t.Fatalf("ecdh: %v", err)
	}
	keyInfo := append(append([]byte("WebPush: info\x00"), subPriv.PublicKey().Bytes()...), asPubBytes...)
	ikm, err := hkdf.Key(sha256.New, shared, authSecret, string(keyInfo), 32)
	if err != nil {
		t.Fatalf("ikm: %v", err)
	}
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if len(plain) == 0 || plain[len(plain)-1] != 0x02 {
		t.Fatalf("missing 0x02 delimiter: %x", plain)
	}
	if got := string(plain[:len(plain)-1]); got != wantPayload {
		t.Errorf("decrypted = %q, want %q", got, wantPayload)
	}

	// 410 Gone maps to ErrGone so stale subscriptions are pruned.
	goneSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusGone)
	}))
	defer goneSrv.Close()
	sub.Endpoint = goneSrv.URL + "/gone"
	if err := sender.Send(context.Background(), sub, []byte("hi"), 60); !errors.Is(err, ErrGone) {
		t.Errorf("410 error = %v, want ErrGone", err)
	}
}

func TestNewSenderRefusesAPublicKeyThatIsNotThePrivateKeys(t *testing.T) {
	key := func() *ecdh.PrivateKey {
		k, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("key: %v", err)
		}
		return k
	}
	ours, other := key(), key()
	_, err := NewSender(Config{
		PublicKey:  base64.RawURLEncoding.EncodeToString(other.PublicKey().Bytes()),
		PrivateKey: base64.RawURLEncoding.EncodeToString(ours.Bytes()),
		Subject:    "mailto:test@example.test",
	})
	if err == nil {
		t.Error("NewSender took a public key that is not the private key's, want it refused")
	}
}

// anyHost lets a test's sender post to its own server.
func anyHost(string) bool { return true }

// testSender returns a sender with a fresh key pair that trusts srv's certificate, and a subscription at srv.
func testSender(t *testing.T, srv *httptest.Server) (*Sender, Subscription) {
	t.Helper()
	key := func() *ecdh.PrivateKey {
		k, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("key: %v", err)
		}
		return k
	}
	vapid, device := key(), key()
	sender, err := NewSender(Config{
		PublicKey:  base64.RawURLEncoding.EncodeToString(vapid.PublicKey().Bytes()),
		PrivateKey: base64.RawURLEncoding.EncodeToString(vapid.Bytes()),
		Subject:    "mailto:test@example.test",
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewSender: %v", err)
	}
	sender.allow = anyHost
	return sender, Subscription{
		Endpoint: srv.URL + "/push/device-secret-token",
		P256DH:   base64.RawURLEncoding.EncodeToString(device.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(make([]byte, 16)),
	}
}

func TestSendErrorNeverHoldsTheEndpoint(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	sender, sub := testSender(t, srv)
	srv.Close()
	err := sender.Send(context.Background(), sub, []byte("hi"), 60)
	if err == nil {
		t.Fatal("Send to a closed server gave no error")
	}
	for _, secret := range []string{"device-secret-token", strings.TrimPrefix(srv.URL, "https://")} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error %q holds %q, want neither the endpoint's host nor its path", err, secret)
		}
	}
}

func TestSendDoesNotFollowARedirect(t *testing.T) {
	followed := false
	elsewhere := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer elsewhere.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+"/internal", http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	sender, sub := testSender(t, srv)
	if err := sender.Send(context.Background(), sub, []byte("hi"), 60); err == nil {
		t.Error("Send answered by a redirect gave no error, want it refused")
	}
	if followed {
		t.Error("Send followed the redirect, want it never to")
	}
}

func TestSendRefusesAnEndpointThatIsNotHTTPS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	sender, sub := testSender(t, srv)
	for _, endpoint := range []string{"http://127.0.0.1:1/push", "http://127.0.0.1:1@push.example/x", "ftp://push.example/x", "not a url"} {
		sub.Endpoint = endpoint
		if err := sender.Send(context.Background(), sub, []byte("hi"), 60); !errors.Is(err, ErrBadEndpoint) {
			t.Errorf("Send to %q = %v, want ErrBadEndpoint", endpoint, err)
		}
	}
}

func TestKnownServiceTakesOnlyTheBrowsersPushServices(t *testing.T) {
	tests := []struct {
		endpoint string
		want     bool
	}{
		{"https://fcm.googleapis.com/fcm/send/abc", true},
		{"https://updates.push.services.mozilla.com/wpush/v2/abc", true},
		{"https://wns2-by3p.notify.windows.com/w/?token=abc", true},
		{"https://web.push.apple.com/abc", true},
		{"https://api.push.apple.com/abc", true},
		{"https://push.example/abc", false},
		{"https://fcm.googleapis.com.evil.example/abc", false},
		{"https://evilnotify.windows.com/abc", false},
		{"https://evil.example/fcm.googleapis.com", false},
		{"https://user@fcm.googleapis.com/abc", false},
		{"https://fcm.googleapis.com:8443/abc", false},
		{"http://fcm.googleapis.com/abc", false},
		{"https://10.0.0.1/abc", false},
		{"not a url", false},
	}
	for _, tt := range tests {
		if got := KnownService(tt.endpoint); got != tt.want {
			t.Errorf("KnownService(%q) = %v, want %v", tt.endpoint, got, tt.want)
		}
	}
}

func TestSendRefusesAnEndpointOfNoKnownService(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the endpoint was called") }))
	defer srv.Close()
	sender, sub := testSender(t, srv)
	sender.allow = KnownService
	if err := sender.Send(context.Background(), sub, []byte("hi"), 60); !errors.Is(err, ErrBadEndpoint) {
		t.Errorf("Send to a host that is no push service = %v, want ErrBadEndpoint", err)
	}
}
