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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	goneSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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
	})
	if err == nil {
		t.Error("NewSender took a public key that is not the private key's, want it refused")
	}
}
