// Package webpush sends RFC 8291 (aes128gcm) Web Push notifications signed with RFC 8292 VAPID ES256 JWTs.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrGone reports that the push service returned 404 or 410, meaning the subscription should be deleted.
var ErrGone = errors.New("push subscription expired or unsubscribed")

// ErrBadEndpoint reports a subscription whose endpoint is not a plain https address of a known push service.
var ErrBadEndpoint = errors.New("webpush: endpoint must be https at a browser's push service")

// pushHosts are the browsers' push services by name: Chrome and those built on it, Firefox, Edge (any host under
// notify.windows.com) and Safari (any host under push.apple.com, as WebKit asks servers to allow).
var pushHosts = []struct{ host, service string }{
	{"fcm.googleapis.com", "google"},
	{"updates.push.services.mozilla.com", "mozilla"},
	{".notify.windows.com", "microsoft"},
	{".push.apple.com", "apple"},
}

// Service names the browser push service endpoint is at (google, mozilla, microsoft or apple), and "" when it is
// not an https address, on the default port and with no user, at one of them.
func Service(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	for _, known := range pushHosts {
		if host == known.host || (strings.HasPrefix(known.host, ".") && strings.HasSuffix(host, known.host)) {
			return known.service
		}
	}
	return ""
}

// KnownService reports whether endpoint is at one of the browsers' push services, as Service tells. A sender posts
// nowhere else.
func KnownService(endpoint string) bool { return Service(endpoint) != "" }

// Subscription holds a browser's PushSubscription endpoint and ECDH/auth secrets (base64url encoded).
type Subscription struct {
	Endpoint string
	P256DH   string
	Auth     string
}

// Config configures a VAPID Web Push sender.
type Config struct {
	PublicKey  string
	PrivateKey string
	Subject    string
	HTTPClient *http.Client
	Now        func() time.Time
}

// String redacts PrivateKey so secrets never leak into logs.
func (c Config) String() string {
	return fmt.Sprintf("webpush.Config{Subject:%q, PublicKeySet:%t, PrivateKey:[REDACTED]}", c.Subject, c.PublicKey != "")
}

// Sender encrypts and delivers Web Push payloads using a VAPID P-256 keypair.
type Sender struct {
	pubRaw  string
	privKey *ecdsa.PrivateKey
	subject string
	hc      *http.Client
	now     func() time.Time
	allow   func(endpoint string) bool
}

// NewSender parses raw base64url VAPID P-256 keys (65-byte uncompressed public, 32-byte scalar private).
func NewSender(cfg Config) (*Sender, error) {
	pubBytes, err := decodeB64URL(cfg.PublicKey)
	if err != nil || len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return nil, errors.New("webpush: invalid VAPID public key (want 65-byte uncompressed P-256 base64url)")
	}
	privBytes, err := decodeB64URL(cfg.PrivateKey)
	if err != nil || len(privBytes) != 32 {
		return nil, errors.New("webpush: invalid VAPID private key (want 32-byte P-256 scalar base64url)")
	}
	subject := strings.TrimSpace(cfg.Subject)
	if subject == "" {
		return nil, errors.New("webpush: a subject is needed, a mailto: or https address a push service can write to")
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), pubBytes)
	if err != nil {
		return nil, errors.New("webpush: VAPID public key is not on P-256")
	}
	priv, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), privBytes)
	if err != nil {
		return nil, errors.New("webpush: invalid VAPID private key (want 32-byte P-256 scalar base64url)")
	}
	if !priv.PublicKey.Equal(pub) {
		return nil, errors.New("webpush: the VAPID public key is not the private key's")
	}
	hc := &http.Client{Timeout: 10 * time.Second}
	if cfg.HTTPClient != nil {
		copied := *cfg.HTTPClient
		hc = &copied
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Sender{
		pubRaw:  base64.RawURLEncoding.EncodeToString(pubBytes),
		privKey: priv,
		subject: subject,
		hc:      hc,
		allow:   KnownService,
		now:     now,
	}, nil
}

// PublicKey returns the base64url-encoded VAPID applicationServerKey for browsers.
func (s *Sender) PublicKey() string { return s.pubRaw }

// Send encrypts payload with RFC 8291 aes128gcm and POSTs it to sub.Endpoint with a VAPID JWT.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte, ttlSeconds int) error {
	u, err := url.Parse(sub.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || !s.allow(sub.Endpoint) {
		return ErrBadEndpoint
	}
	body, err := EncryptPayload(sub, payload)
	if err != nil {
		return err
	}
	aud := u.Scheme + "://" + u.Host
	token, err := s.vapidJWT(aud)
	if err != nil {
		return err
	}
	if ttlSeconds <= 0 {
		ttlSeconds = 120
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", strconv.Itoa(ttlSeconds))
	req.Header.Set("Urgency", "high")
	req.Header.Set("Authorization", fmt.Sprintf("vapid t=%s, k=%s", token, s.pubRaw))

	resp, err := s.hc.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("webpush: calling the push service: %s", strings.ReplaceAll(err.Error(), u.Host, "the push service"))
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return ErrGone
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webpush: push service returned status %d", resp.StatusCode)
	}
	return nil
}

func (s *Sender) vapidJWT(aud string) (string, error) {
	claims := jwt.MapClaims{
		"aud": aud,
		"exp": s.now().UTC().Add(12 * time.Hour).Unix(),
		"sub": s.subject,
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	return tok.SignedString(s.privKey)
}

// EncryptPayload encodes payload using RFC 8291 / RFC 8188 aes128gcm content coding.
func EncryptPayload(sub Subscription, payload []byte) ([]byte, error) {
	uaPubBytes, err := decodeB64URL(sub.P256DH)
	if err != nil {
		return nil, fmt.Errorf("webpush: decode p256dh: %w", err)
	}
	authSecret, err := decodeB64URL(sub.Auth)
	if err != nil || len(authSecret) != 16 {
		return nil, errors.New("webpush: invalid auth secret (want 16 bytes)")
	}
	uaPub, err := ecdh.P256().NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, fmt.Errorf("webpush: invalid p256dh key: %w", err)
	}
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("webpush: generate ephemeral key: %w", err)
	}
	asPubBytes := asPriv.PublicKey().Bytes()

	ecdhSecret, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, fmt.Errorf("webpush: ecdh: %w", err)
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("webpush: salt: %w", err)
	}

	// RFC 8291 §3.3: IKM = HKDF(salt=auth_secret, ikm=ecdh_secret, info="WebPush: info\x00" || ua_public || as_public, L=32)
	keyInfo := make([]byte, 0, 14+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm, err := hkdf.Key(sha256.New, ecdhSecret, authSecret, string(keyInfo), 32)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive ikm: %w", err)
	}

	// RFC 8188 §2.2 / §2.3: CEK (16 bytes) and Nonce (12 bytes).
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive cek: %w", err)
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive nonce: %w", err)
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// Single final record: payload || 0x02 (delimiter for last record).
	plain := make([]byte, len(payload)+1)
	copy(plain, payload)
	plain[len(payload)] = 0x02
	ciphertext := gcm.Seal(nil, nonce, plain, nil)

	// RFC 8188 header: salt(16) || rs(4, big-endian uint32=4096) || idlen(1) || keyid(65).
	header := make([]byte, 0, 16+4+1+len(asPubBytes)+len(ciphertext))
	header = append(header, salt...)
	var rs [4]byte
	binary.BigEndian.PutUint32(rs[:], 4096)
	header = append(header, rs[:]...)
	header = append(header, byte(len(asPubBytes)))
	header = append(header, asPubBytes...)
	header = append(header, ciphertext...)
	return header, nil
}

func decodeB64URL(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "=")
	return base64.RawURLEncoding.DecodeString(s)
}
