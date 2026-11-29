package sessioncache

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"shopbd/backend/internal/redisx"
	"shopbd/backend/internal/service"
)

func TestEncodeDecode(t *testing.T) {
	exp := time.Unix(1_900_000_000, 0)
	for _, st := range []service.SessionState{
		{UserID: "u1", ExpiresAt: exp},
		{UserID: "u1", Revoked: true},
	} {
		got, ok := decode(encode(st))
		if !ok || got.UserID != st.UserID || got.Revoked != st.Revoked || !got.ExpiresAt.Equal(st.ExpiresAt) {
			t.Fatalf("round trip %+v -> %+v (%v)", st, got, ok)
		}
	}
	for _, bad := range []string{"", "x", "a|notanumber|u", "a|1|", "r", "z|1|u"} {
		if _, ok := decode(bad); ok {
			t.Fatalf("decode(%q) should fail", bad)
		}
	}
}

// TestRedis runs against a real Redis when SESSION_TEST_REDIS_URL is set
// (for example redis://localhost:6379/15), like the other Redis integration
// tests. It is skipped otherwise.
func TestRedis(t *testing.T) {
	url := os.Getenv("SESSION_TEST_REDIS_URL")
	if url == "" {
		t.Skip("SESSION_TEST_REDIS_URL not set")
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	c := redis.NewClient(opt)
	defer c.Close()
	ctx := context.Background()
	prefix := "shopbd:test:sess:" + time.Now().Format("150405.000000") + ":"
	r := New(c, prefix, time.Second, redisx.NewBreaker(3, time.Second))

	if _, found, err := r.Get(ctx, "s1"); err != nil || found {
		t.Fatalf("empty get: found=%v err=%v", found, err)
	}
	exp := time.Now().Add(time.Hour).Truncate(time.Second)
	if err := r.Put(ctx, "s1", service.SessionState{UserID: "u1", ExpiresAt: exp}, time.Minute); err != nil {
		t.Fatal(err)
	}
	st, found, err := r.Get(ctx, "s1")
	if err != nil || !found || st.Revoked || st.UserID != "u1" || !st.ExpiresAt.Equal(exp) {
		t.Fatalf("active get: %+v %v %v", st, found, err)
	}
	if err := r.Put(ctx, "s1", service.SessionState{UserID: "u1", Revoked: true}, time.Minute); err != nil {
		t.Fatal(err)
	}
	if st, found, _ = r.Get(ctx, "s1"); !found || !st.Revoked {
		t.Fatalf("revocation must overwrite the active state: %+v", st)
	}

	first, err := r.TryTouch(ctx, "s1", time.Minute)
	if err != nil || !first {
		t.Fatalf("first touch: %v %v", first, err)
	}
	if again, _ := r.TryTouch(ctx, "s1", time.Minute); again {
		t.Fatal("second touch inside the interval must be refused")
	}
	c.Del(ctx, r.stateKey("s1"), r.touchKey("s1"))
}
