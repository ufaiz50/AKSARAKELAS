package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
)

const (
	NamespaceSchoolProfile = "school_profile"
	NamespaceAcademics     = "academics"
	NamespaceDashboard     = "dashboard"

	defaultRedisOpTimeout = 300 * time.Millisecond
)

// RedisStore is the minimal Redis command subset required for O(1) versioned
// tenant caching (never uses KEYS * or SCAN).
type RedisStore interface {
	Get(ctx context.Context, key string) *redis.StringCmd
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd
	Incr(ctx context.Context, key string) *redis.IntCmd
}

// TenantCache provides multi-tenant isolated JSON caching with O(1) namespace
// invalidation via monotonically increasing per-tenant version counters.
// When the underlying Redis client is nil or unreachable, all operations degrade
// safely into cache-miss / no-op fallbacks.
type TenantCache struct {
	store   RedisStore
	timeout time.Duration
}

// NewTenantCache wraps an optional *redis.Client. Passing nil returns a safe
// no-op TenantCache.
func NewTenantCache(client *redis.Client) *TenantCache {
	if client == nil {
		return &TenantCache{store: nil, timeout: defaultRedisOpTimeout}
	}
	return &TenantCache{store: client, timeout: defaultRedisOpTimeout}
}

// NewTenantCacheWithStore wraps any RedisStore implementation (primarily for tests).
func NewTenantCacheWithStore(store RedisStore) *TenantCache {
	return &TenantCache{store: store, timeout: defaultRedisOpTimeout}
}

// Enabled reports whether a backing Redis store is attached.
func (tc *TenantCache) Enabled() bool {
	return tc != nil && tc.store != nil
}

// VersionKey returns the Redis key storing the O(1) generation counter for a
// tenant namespace: ak:t:<school_id>:ver:<namespace>.
func VersionKey(schoolID, namespace string) string {
	return fmt.Sprintf("ak:t:%s:ver:%s", strings.TrimSpace(schoolID), strings.TrimSpace(namespace))
}

// DataKey returns the versioned tenant-scoped Redis key:
// ak:t:<school_id>:v<gen>:<namespace>:<subkey>.
func DataKey(schoolID string, gen int64, namespace, subkey string) string {
	return fmt.Sprintf("ak:t:%s:v%d:%s:%s",
		strings.TrimSpace(schoolID),
		gen,
		strings.TrimSpace(namespace),
		strings.TrimSpace(subkey),
	)
}

func (tc *TenantCache) opContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := tc.timeout
	if timeout <= 0 {
		timeout = defaultRedisOpTimeout
	}
	return context.WithTimeout(ctx, timeout)
}

func (tc *TenantCache) currentGen(ctx context.Context, schoolID, namespace string) (int64, error) {
	raw, err := tc.store.Get(ctx, VersionKey(schoolID, namespace)).Result()
	if err == redis.Nil {
		// Generation starts at 0 so the very first INCR bumps to 1 and immediately
		// invalidates all v0 entries in O(1).
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	gen, parseErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if parseErr != nil || gen < 0 {
		return 0, nil
	}
	return gen, nil
}

// GetJSON reads a cached JSON value for (schoolID, namespace, subkey) into dest.
// Returns true on cache hit; returns false on miss, nil store, invalid inputs,
// Redis error, or JSON unmarshal error.
func (tc *TenantCache) GetJSON(ctx context.Context, schoolID, namespace, subkey string, dest interface{}) bool {
	if tc == nil || tc.store == nil || dest == nil {
		return false
	}
	sid := strings.TrimSpace(schoolID)
	ns := strings.TrimSpace(namespace)
	sk := strings.TrimSpace(subkey)
	if sid == "" || ns == "" || sk == "" {
		return false
	}

	rctx, cancel := tc.opContext(ctx)
	defer cancel()

	gen, err := tc.currentGen(rctx, sid, ns)
	if err != nil {
		return false
	}
	raw, err := tc.store.Get(rctx, DataKey(sid, gen, ns, sk)).Result()
	if err != nil || raw == "" {
		return false
	}
	if err := json.Unmarshal([]byte(raw), dest); err != nil {
		return false
	}
	return true
}

// SetJSON marshals val as JSON and writes it to the current tenant namespace
// generation with the given TTL. No-op when Redis is nil or inputs are empty.
func (tc *TenantCache) SetJSON(ctx context.Context, schoolID, namespace, subkey string, val interface{}, ttl time.Duration) error {
	if tc == nil || tc.store == nil || ttl <= 0 {
		return nil
	}
	sid := strings.TrimSpace(schoolID)
	ns := strings.TrimSpace(namespace)
	sk := strings.TrimSpace(subkey)
	if sid == "" || ns == "" || sk == "" {
		return nil
	}

	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}

	rctx, cancel := tc.opContext(ctx)
	defer cancel()

	gen, err := tc.currentGen(rctx, sid, ns)
	if err != nil {
		return err
	}
	return tc.store.Set(rctx, DataKey(sid, gen, ns, sk), string(raw), ttl).Err()
}

// Invalidate performs O(1) namespace invalidation for a single tenant by
// incrementing ak:t:<school_id>:ver:<namespace>. Never affects other tenants
// and never executes KEYS *.
func (tc *TenantCache) Invalidate(ctx context.Context, schoolID, namespace string) error {
	if tc == nil || tc.store == nil {
		return nil
	}
	sid := strings.TrimSpace(schoolID)
	ns := strings.TrimSpace(namespace)
	if sid == "" || ns == "" {
		return nil
	}

	rctx, cancel := tc.opContext(ctx)
	defer cancel()

	return tc.store.Incr(rctx, VersionKey(sid, ns)).Err()
}
