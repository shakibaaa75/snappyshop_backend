// Package sessioncache keeps the per-request session check off MongoDB.
//
// Each session has one small Redis value:
//
//	shopbd:sess:s:<sid> = "a|<expiresUnix>|<userID>"   active
//	                     = "r|<userID>"                 revoked
//
// and one throttle key for last-active writes:
//
//	shopbd:sess:t:<sid>   SET NX PX <interval>
//
// Losing either (eviction, restart, flush) is harmless: a missing state is
// read from MongoDB again, and a missing throttle key just allows one extra
// last-active write. Every error is returned to the caller, which then uses
// MongoDB; a circuit breaker stops calling an unhealthy Redis for a few
// seconds so an outage costs one fast failure per request, not a timeout.
package sessioncache

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"shopbd/backend/internal/redisx"
	"shopbd/backend/internal/service"
)

// ErrUnavailable is returned while the breaker is open.
var ErrUnavailable = errors.New("sessioncache: redis unavailable")

// Redis implements service.SessionCache.
type Redis struct {
	c       *redis.Client
	prefix  string
	timeout time.Duration
	br      *redisx.Breaker
}

var _ service.SessionCache = (*Redis)(nil)

// New returns a cache on c. prefix defaults to "shopbd:sess:", opTimeout to
// 150ms. br may be nil (no breaker).
func New(c *redis.Client, prefix string, opTimeout time.Duration, br *redisx.Breaker) *Redis {
	if prefix == "" {
		prefix = "shopbd:sess:"
	}
	if opTimeout <= 0 {
		opTimeout = 150 * time.Millisecond
	}
	return &Redis{c: c, prefix: prefix, timeout: opTimeout, br: br}
}

func (r *Redis) stateKey(sid string) string { return r.prefix + "s:" + sid }
func (r *Redis) touchKey(sid string) string { return r.prefix + "t:" + sid }

func (r *Redis) begin(ctx context.Context) (context.Context, context.CancelFunc, error) {
	if r.br != nil && !r.br.Allow() {
		return nil, nil, ErrUnavailable
	}
	c, cancel := context.WithTimeout(ctx, r.timeout)
	return c, cancel, nil
}

func (r *Redis) done(err error) {
	if r.br == nil {
		return
	}
	if err != nil && !errors.Is(err, redis.Nil) {
		r.br.Failure()
		return
	}
	r.br.Success()
}

func (r *Redis) Get(ctx context.Context, sid string) (service.SessionState, bool, error) {
	c, cancel, err := r.begin(ctx)
	if err != nil {
		return service.SessionState{}, false, err
	}
	defer cancel()
	v, err := r.c.Get(c, r.stateKey(sid)).Result()
	r.done(err)
	if errors.Is(err, redis.Nil) {
		return service.SessionState{}, false, nil
	}
	if err != nil {
		return service.SessionState{}, false, err
	}
	st, ok := decode(v)
	if !ok {
		return service.SessionState{}, false, nil // unreadable: treat as a miss
	}
	return st, true, nil
}

func (r *Redis) Put(ctx context.Context, sid string, st service.SessionState, ttl time.Duration) error {
	c, cancel, err := r.begin(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	err = r.c.Set(c, r.stateKey(sid), encode(st), ttl).Err()
	r.done(err)
	if err != nil && st.Revoked {
		// A revocation must not be lost to one dropped packet: try once more.
		c2, cancel2 := context.WithTimeout(context.WithoutCancel(ctx), r.timeout)
		defer cancel2()
		err = r.c.Set(c2, r.stateKey(sid), encode(st), ttl).Err()
		r.done(err)
	}
	return err
}

func (r *Redis) TryTouch(ctx context.Context, sid string, interval time.Duration) (bool, error) {
	c, cancel, err := r.begin(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	ok, err := r.c.SetNX(c, r.touchKey(sid), "1", interval).Result()
	r.done(err)
	return ok, err
}

func encode(st service.SessionState) string {
	if st.Revoked {
		return "r|" + st.UserID
	}
	return "a|" + strconv.FormatInt(st.ExpiresAt.Unix(), 10) + "|" + st.UserID
}

func decode(v string) (service.SessionState, bool) {
	parts := strings.SplitN(v, "|", 3)
	switch {
	case len(parts) == 2 && parts[0] == "r":
		return service.SessionState{UserID: parts[1], Revoked: true}, true
	case len(parts) == 3 && parts[0] == "a":
		exp, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || parts[2] == "" {
			return service.SessionState{}, false
		}
		return service.SessionState{UserID: parts[2], ExpiresAt: time.Unix(exp, 0)}, true
	}
	return service.SessionState{}, false
}
