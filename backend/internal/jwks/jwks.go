// Package jwks keeps a provider's RSA signing keys, read from its published key set (JWKS): fetched when a token
// names a key not seen yet, at most once every few minutes, or seconds after a fetch that failed.
package jwks

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"
)

const (
	// refetchAfter limits how often an unknown key id makes the keys be fetched again.
	refetchAfter = 5 * time.Minute
	// retryAfter is how soon a fetch that failed is tried again.
	retryAfter = 5 * time.Second
)

var errUnknown = errors.New("unknown signing key")

// Keys is one provider's signing keys, fetched from its key set when needed.
type Keys struct {
	url  string
	http *http.Client
	now  func() time.Time

	// mu guards keys, and is never held during a fetch.
	mu   sync.Mutex
	keys map[string]*rsa.PublicKey

	// fetching lets one fetch run at a time, and guards fetched and failed: when the last one ended, and its error.
	fetching sync.Mutex
	fetched  time.Time
	failed   error
}

// New returns the keys published at url, fetched through hc, which needs a timeout, with now timing the fetches.
func New(url string, hc *http.Client, now func() time.Time) *Keys {
	return &Keys{url: url, http: hc, now: now, keys: map[string]*rsa.PublicKey{}}
}

// Key returns the signing key with this id, fetching the keys when it is unknown and they were not fetched lately.
func (k *Keys) Key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if key, ok := k.known(kid); ok {
		return key, nil
	}
	k.fetching.Lock()
	defer k.fetching.Unlock()
	if key, ok := k.known(kid); ok {
		return key, nil
	}
	since := k.now().Sub(k.fetched)
	if k.failed != nil && since < retryAfter {
		return nil, fmt.Errorf("not trying for the signing keys again yet: %w", k.failed)
	}
	if k.failed == nil && !k.fetched.IsZero() && since < refetchAfter {
		return nil, errUnknown
	}
	// The keys serve everyone, so the visitor who asked first may leave without stopping the fetch.
	keys, err := k.fetch(context.WithoutCancel(ctx))
	k.fetched, k.failed = k.now(), err
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	k.keys = keys
	k.mu.Unlock()
	if key, ok := keys[kid]; ok {
		return key, nil
	}
	return nil, errUnknown
}

// known returns the key with this id if it has been fetched.
func (k *Keys) known(kid string) (*rsa.PublicKey, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	key, ok := k.keys[kid]
	return key, ok
}

// fetch reads the RSA keys in the key set.
func (k *Keys) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, fmt.Errorf("fetching signing keys: %w", err)
	}
	resp, err := k.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching signing keys: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching signing keys: status %d", resp.StatusCode)
	}
	var body struct {
		Keys []struct {
			Kid, Kty, N, E string
		} `json:"keys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("reading signing keys: %w", err)
	}
	keys := map[string]*rsa.PublicKey{}
	for _, key := range body.Keys {
		if key.Kty != "RSA" || key.Kid == "" {
			continue
		}
		n, errN := base64.RawURLEncoding.DecodeString(key.N)
		e, errE := base64.RawURLEncoding.DecodeString(key.E)
		if errN != nil || errE != nil || len(e) == 0 || len(e) > 4 {
			continue
		}
		keys[key.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return nil, errors.New("fetching signing keys: none usable")
	}
	return keys, nil
}
