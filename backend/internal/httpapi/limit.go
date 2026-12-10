// A limit on how often a sign-in's code is exchanged with its provider, so that replayed callbacks cannot spend the
// provider's own allowance for this api. Kept in memory, per api process.
package httpapi

import (
	"context"
	"crypto/sha256"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// exchangesPerVisitor is how many codes one visitor may have exchanged a minute, across the providers.
	exchangesPerVisitor = 5
	// cgeExchangesPerMinute caps this process's exchanges with CGE, which allows our address 30 a minute in all.
	cgeExchangesPerMinute = 12
)

// limiter allows each key so many events in each window of time, counted from the key's first.
type limiter struct {
	limit  int
	window time.Duration
	mu     sync.Mutex
	seen   map[string]*tally
}

type tally struct {
	since time.Time
	n     int
}

// newLimiter returns a limiter of limit events a window for each key.
func newLimiter(limit int, window time.Duration) *limiter {
	return &limiter{limit: limit, window: window, seen: map[string]*tally{}}
}

// allow counts an event for key at now and reports whether it is within the limit. Keys whose window has passed
// are forgotten once many are held.
func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.seen) >= 1024 {
		for k, t := range l.seen {
			if now.Sub(t.since) >= l.window {
				delete(l.seen, k)
			}
		}
	}
	t := l.seen[key]
	if t == nil || now.Sub(t.since) >= l.window {
		t = &tally{since: now}
		l.seen[key] = t
	}
	t.n++
	return t.n <= l.limit
}

type visitorKey struct{}

// withVisitor puts who sent r in its context, for the limits alone: a hash of the address Cloudflare saw, else the
// connection's. It is never logged or stored.
func withVisitor(ctx context.Context, r *http.Request) context.Context {
	from := r.Header.Get("CF-Connecting-IP")
	if from == "" {
		from, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	h := sha256.Sum256([]byte(from))
	return context.WithValue(ctx, visitorKey{}, string(h[:]))
}

// visitorFrom returns the visitor withVisitor found, or "" for none.
func visitorFrom(ctx context.Context) string {
	v, _ := ctx.Value(visitorKey{}).(string)
	return v
}
