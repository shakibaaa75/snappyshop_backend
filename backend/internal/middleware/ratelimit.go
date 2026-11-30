package middleware

import (
	"log/slog"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"shopbd/backend/internal/apperr"
	"shopbd/backend/internal/httpx"
)

// KeyedLimiter is an in-memory token-bucket limiter keyed by an arbitrary
// string (client IP, email, ...). It is per-process: with several API
// instances each one enforces its own limit.
type KeyedLimiter struct {
	mu        sync.Mutex
	entries   map[string]*limiterEntry
	limit     rate.Limit
	burst     int
	ttl       time.Duration
	lastSweep time.Time
	now       func() time.Time
}

type limiterEntry struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

// NewKeyedLimiter allows `burst` immediate requests per key and then one more
// every `every`.
func NewKeyedLimiter(every time.Duration, burst int) *KeyedLimiter {
	ttl := 10 * time.Minute
	if need := 2 * time.Duration(burst) * every; need > ttl {
		ttl = need
	}
	return &KeyedLimiter{
		entries:   make(map[string]*limiterEntry),
		limit:     rate.Every(every),
		burst:     burst,
		ttl:       ttl,
		lastSweep: time.Now(),
		now:       time.Now,
	}
}

// Allow reports whether the key may proceed; if not, how long to wait.
func (k *KeyedLimiter) Allow(key string) (bool, time.Duration) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	if now.Sub(k.lastSweep) > time.Minute {
		for key, e := range k.entries {
			if now.Sub(e.lastSeen) > k.ttl {
				delete(k.entries, key)
			}
		}
		k.lastSweep = now
	}
	e, ok := k.entries[key]
	if !ok {
		e = &limiterEntry{lim: rate.NewLimiter(k.limit, k.burst)}
		k.entries[key] = e
	}
	e.lastSeen = now
	r := e.lim.ReserveN(now, 1)
	if !r.OK() {
		return false, k.ttl
	}
	if d := r.DelayFrom(now); d > 0 {
		r.CancelAt(now)
		return false, d
	}
	return true, 0
}

// ClientIP returns the visitor's address.
//
// With trustProxy false it is always the TCP peer. With trustProxy true the
// answer comes from the installed ProxyPolicy (see proxy_trust.go): a signed
// hand-off from the Next.js server, or X-Forwarded-For / CF-Connecting-IP /
// X-Real-IP, but only when the TCP peer is inside TRUSTED_PROXY_CIDRS, and
// never "the last entry" or "the first entry" blindly. A direct request from
// anywhere else cannot choose its own address.
func ClientIP(r *http.Request, trustProxy bool) string {
	if !trustProxy {
		return peerString(r)
	}
	// ClientContext already resolved this request; reuse it (this also keeps
	// the HMAC check to one per request).
	if v, ok := r.Context().Value(viewKey{}).(ClientView); ok {
		return v.IP
	}
	p := defaultPolicy.Load()
	if p == nil || !p.enabled {
		p = fallbackPolicy
	}
	return p.Resolve(r).IP
}

// RequestIP is the address ClientContext resolved for this request, for code
// that has no TrustProxy flag of its own (audit logs). Without ClientContext
// in front it is the TCP peer, never a header value.
func RequestIP(r *http.Request) string {
	if v, ok := r.Context().Value(viewKey{}).(ClientView); ok {
		return v.IP
	}
	return peerString(r)
}

// RateLimit limits requests per client IP.
func RateLimit(l *KeyedLimiter, trustProxy bool, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ok, wait := l.Allow(ClientIP(r, trustProxy)); !ok {
				httpx.WriteError(w, r, apperr.RateLimited(wait), log)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
