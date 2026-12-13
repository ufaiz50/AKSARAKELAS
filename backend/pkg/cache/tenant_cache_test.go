package cache

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
)

type memRedisEntry struct {
	val       string
	expiresAt time.Time
}

type fakeRedisStore struct {
	mu      sync.Mutex
	entries map[string]memRedisEntry
	now     time.Time
	failErr error
}

func newFakeRedisStore() *fakeRedisStore {
	return &fakeRedisStore{
		entries: make(map[string]memRedisEntry),
		now:     time.Now().UTC(),
	}
}

func (f *fakeRedisStore) Get(ctx context.Context, key string) *redis.StringCmd {
	cmd := redis.NewStringCmd(ctx, "get", key)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		cmd.SetErr(f.failErr)
		return cmd
	}
	e, ok := f.entries[key]
	if !ok || (!e.expiresAt.IsZero() && !f.now.Before(e.expiresAt)) {
		delete(f.entries, key)
		cmd.SetErr(redis.Nil)
		return cmd
	}
	cmd.SetVal(e.val)
	return cmd
}

func (f *fakeRedisStore) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	cmd := redis.NewStatusCmd(ctx, "set", key, value)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		cmd.SetErr(f.failErr)
		return cmd
	}
	var exp time.Time
	if expiration > 0 {
		exp = f.now.Add(expiration)
	}
	var s string
	switch v := value.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		s = ""
	}
	f.entries[key] = memRedisEntry{val: s, expiresAt: exp}
	cmd.SetVal("OK")
	return cmd
}

func (f *fakeRedisStore) Incr(ctx context.Context, key string) *redis.IntCmd {
	cmd := redis.NewIntCmd(ctx, "incr", key)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failErr != nil {
		cmd.SetErr(f.failErr)
		return cmd
	}
	var cur int64
	if e, ok := f.entries[key]; ok {
		cur, _ = strconv.ParseInt(e.val, 10, 64)
	}
	cur++
	f.entries[key] = memRedisEntry{val: strconv.FormatInt(cur, 10)}
	cmd.SetVal(cur)
	return cmd
}

func TestTenantCache_TenantIsolationAndVersionInvalidation(t *testing.T) {
	store := newFakeRedisStore()
	tc := NewTenantCacheWithStore(store)
	ctx := context.Background()

	type samplePayload struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}

	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"

	mustNoError(t, tc.SetJSON(ctx, schoolA, NamespaceSchoolProfile, "full", samplePayload{Name: "SMPN 1", Count: 10}, 5*time.Minute))
	mustNoError(t, tc.SetJSON(ctx, schoolB, NamespaceSchoolProfile, "full", samplePayload{Name: "SMPN 2", Count: 20}, 5*time.Minute))

	// Verify exact key format includes school_id + version generation
	_, hasKeyA := store.entries["ak:t:"+schoolA+":v0:school_profile:full"]
	_, hasKeyB := store.entries["ak:t:"+schoolB+":v0:school_profile:full"]
	assert.True(t, hasKeyA)
	assert.True(t, hasKeyB)

	// Tenant A reads only Tenant A data; Tenant B reads only Tenant B data
	var gotA, gotB samplePayload
	assert.True(t, tc.GetJSON(ctx, schoolA, NamespaceSchoolProfile, "full", &gotA))
	assert.True(t, tc.GetJSON(ctx, schoolB, NamespaceSchoolProfile, "full", &gotB))
	assert.Equal(t, "SMPN 1", gotA.Name)
	assert.Equal(t, "SMPN 2", gotB.Name)

	// O(1) invalidate School A -> School A misses, School B remains hot!
	mustNoError(t, tc.Invalidate(ctx, schoolA, NamespaceSchoolProfile))
	assert.Equal(t, "1", store.entries["ak:t:"+schoolA+":ver:school_profile"].val)

	var afterInvA, afterInvB samplePayload
	assert.False(t, tc.GetJSON(ctx, schoolA, NamespaceSchoolProfile, "full", &afterInvA))
	assert.True(t, tc.GetJSON(ctx, schoolB, NamespaceSchoolProfile, "full", &afterInvB))
	assert.Equal(t, "SMPN 2", afterInvB.Name)

	// Re-populating School A writes under v1 and hits cleanly
	mustNoError(t, tc.SetJSON(ctx, schoolA, NamespaceSchoolProfile, "full", samplePayload{Name: "SMPN 1 Baru", Count: 11}, 5*time.Minute))
	_, hasKeyAv1 := store.entries["ak:t:"+schoolA+":v1:school_profile:full"]
	assert.True(t, hasKeyAv1)
	assert.True(t, tc.GetJSON(ctx, schoolA, NamespaceSchoolProfile, "full", &afterInvA))
	assert.Equal(t, "SMPN 1 Baru", afterInvA.Name)

	// TTL expiry causes miss
	store.now = store.now.Add(6 * time.Minute)
	assert.False(t, tc.GetJSON(ctx, schoolA, NamespaceSchoolProfile, "full", &afterInvA))
}

func TestTenantCache_NilAndErrorFallback(t *testing.T) {
	ctx := context.Background()
	nilCache := NewTenantCache(nil)
	assert.False(t, nilCache.Enabled())

	var out map[string]string
	assert.False(t, nilCache.GetJSON(ctx, "school-1", NamespaceDashboard, "admin", &out))
	assert.NoError(t, nilCache.SetJSON(ctx, "school-1", NamespaceDashboard, "admin", map[string]string{"a": "b"}, time.Minute))
	assert.NoError(t, nilCache.Invalidate(ctx, "school-1", NamespaceDashboard))

	// Simulated Redis outage fails open cleanly (cache miss, no panic)
	store := newFakeRedisStore()
	store.failErr = errors.New("connection refused")
	errCache := NewTenantCacheWithStore(store)
	assert.False(t, errCache.GetJSON(ctx, "school-1", NamespaceAcademics, "years", &out))
	assert.Error(t, errCache.SetJSON(ctx, "school-1", NamespaceAcademics, "years", map[string]string{"a": "b"}, time.Minute))
	assert.Error(t, errCache.Invalidate(ctx, "school-1", NamespaceAcademics))
}

func mustNoError(t *testing.T, err error, msgAndArgs ...interface{}) {
	t.Helper()
	if !assert.NoError(t, err, msgAndArgs...) {
		t.FailNow()
	}
}
