package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"golang.org/x/time/rate"
)

const rateLimitExceededMsg = "terlalu banyak percobaan, coba lagi nanti"

// NewOptionalRedisClient returns a Redis client when REDIS_ADDR or REDIS_HOST is set.
// Returns nil when Redis is not configured so local dev and unit tests fall back cleanly
// to in-memory storage without network timeouts.
func NewOptionalRedisClient() *redis.Client {
	addr := strings.TrimSpace(os.Getenv("REDIS_ADDR"))
	if addr == "" {
		host := strings.TrimSpace(os.Getenv("REDIS_HOST"))
		if host == "" {
			return nil
		}
		port := strings.TrimSpace(os.Getenv("REDIS_PORT"))
		if port == "" {
			port = "6379"
		}
		if strings.Contains(host, ":") {
			addr = host
		} else {
			addr = host + ":" + port
		}
	}
	return redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     os.Getenv("REDIS_PASSWORD"),
		DB:           0,
		DialTimeout:  500 * time.Millisecond,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
		MaxRetries:   1,
	})
}

type memCounter struct {
	count     int64
	expiresAt time.Time
}

// RateLimitStore provides Redis-backed fixed-window counters with automatic
// in-memory fallback when Redis is unset or unreachable.
type RateLimitStore struct {
	redisClient *redis.Client
	mu          sync.Mutex
	mem         map[string]*memCounter
	nowFn       func() time.Time
}

// NewRateLimitStore creates a RateLimitStore using the optional redis client.
// Passing nil uses purely in-memory counters.
func NewRateLimitStore(redisClient *redis.Client) *RateLimitStore {
	return &RateLimitStore{
		redisClient: redisClient,
		mem:         make(map[string]*memCounter),
		nowFn:       time.Now,
	}
}

func (s *RateLimitStore) now() time.Time {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

// Reset clears all in-memory counters (used by tests).
func (s *RateLimitStore) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mem = make(map[string]*memCounter)
}

func (s *RateLimitStore) getCountAndTTL(ctx context.Context, key string) (int64, time.Duration) {
	if s.redisClient != nil {
		rctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
		defer cancel()
		pipe := s.redisClient.Pipeline()
		getCmd := pipe.Get(rctx, key)
		ttlCmd := pipe.TTL(rctx, key)
		_, err := pipe.Exec(rctx)
		if err == nil || err == redis.Nil {
			valStr, gErr := getCmd.Result()
			if gErr == redis.Nil {
				return 0, 0
			}
			if gErr == nil {
				cnt, _ := strconv.ParseInt(valStr, 10, 64)
				ttl, _ := ttlCmd.Result()
				if ttl < 0 {
					ttl = 0
				}
				return cnt, ttl
			}
		}
	}

	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.mem[key]
	if !ok || !now.Before(entry.expiresAt) {
		delete(s.mem, key)
		return 0, 0
	}
	return entry.count, entry.expiresAt.Sub(now)
}

func (s *RateLimitStore) incrWithTTL(ctx context.Context, key string, window time.Duration) (int64, time.Duration) {
	if s.redisClient != nil {
		rctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
		defer cancel()
		cnt, err := s.redisClient.Incr(rctx, key).Result()
		if err == nil {
			if cnt == 1 {
				_ = s.redisClient.Expire(rctx, key, window).Err()
				return cnt, window
			}
			ttl, ttlErr := s.redisClient.TTL(rctx, key).Result()
			if ttlErr != nil || ttl <= 0 {
				_ = s.redisClient.Expire(rctx, key, window).Err()
				ttl = window
			}
			return cnt, ttl
		}
	}

	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.mem) > 4096 {
		for k, v := range s.mem {
			if !now.Before(v.expiresAt) {
				delete(s.mem, k)
			}
		}
	}

	entry, ok := s.mem[key]
	if !ok || !now.Before(entry.expiresAt) {
		entry = &memCounter{count: 1, expiresAt: now.Add(window)}
		s.mem[key] = entry
		return 1, window
	}
	entry.count++
	return entry.count, entry.expiresAt.Sub(now)
}

func writeRateLimitExceeded(c *gin.Context, retryAfter time.Duration) {
	secs := int(math.Ceil(retryAfter.Seconds()))
	if secs < 1 {
		secs = 1
	}
	c.Header("Retry-After", strconv.Itoa(secs))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
		"error":       rateLimitExceededMsg,
		"retry_after": secs,
	})
}

// WindowRateLimiter applies a fixed-window rate limit per key (defaulting to ClientIP).
func WindowRateLimiter(store *RateLimitStore, prefix string, limit int, window time.Duration, keyFn func(*gin.Context) string) gin.HandlerFunc {
	if store == nil {
		store = NewRateLimitStore(nil)
	}
	if limit <= 0 {
		limit = 60
	}
	if window <= 0 {
		window = time.Minute
	}
	return func(c *gin.Context) {
		ident := ""
		if keyFn != nil {
			ident = strings.TrimSpace(keyFn(c))
		}
		if ident == "" {
			ident = c.ClientIP()
		}
		key := fmt.Sprintf("ak:rl:%s:%s", prefix, ident)
		cnt, ttl := store.incrWithTTL(c.Request.Context(), key, window)
		if cnt > int64(limit) {
			writeRateLimitExceeded(c, ttl)
			return
		}
		c.Next()
	}
}

// FailureLimiterConfig configures a school-NAT-safe failure-weighted rate limiter.
// Valid requests from a shared school NAT IP enjoy a generous per-minute ceiling
// (>= 120 req/min/IP), while failed attempts (401/400) are tightly throttled.
type FailureLimiterConfig struct {
	Store                *RateLimitStore
	Prefix               string
	ValidLimitPerMin     int
	MaxInFlightPerIP     int
	FailShortLimit       int
	FailShortWindow      time.Duration
	FailLongLimit        int
	FailLongWindow       time.Duration
	SecondaryKeyFunc     func(*gin.Context) string
	SecondaryFailLimit   int
	SecondaryFailWindow  time.Duration
	CountFailureStatuses func(status int) bool
}

// FailureWeightedRateLimiter enforces NAT-safe throttling by separating failed attempts
// from successful requests, bounded by a per-IP in-flight concurrency semaphore to
// block parallel burst bypasses.
func FailureWeightedRateLimiter(cfg FailureLimiterConfig) gin.HandlerFunc {
	store := cfg.Store
	if store == nil {
		store = NewRateLimitStore(nil)
	}
	if cfg.ValidLimitPerMin <= 0 {
		cfg.ValidLimitPerMin = 120
	}
	maxInFlight := cfg.MaxInFlightPerIP
	if maxInFlight <= 0 {
		maxInFlight = 10
	}
	isFailure := cfg.CountFailureStatuses
	if isFailure == nil {
		isFailure = func(status int) bool {
			return status == http.StatusUnauthorized || status == http.StatusBadRequest
		}
	}

	var inFlightMu sync.Mutex
	inFlightByIP := make(map[string]int)

	return func(c *gin.Context) {
		ctx := c.Request.Context()
		ip := strings.TrimSpace(c.ClientIP())
		if ip == "" {
			ip = "unknown"
		}

		inFlightMu.Lock()
		if inFlightByIP[ip] >= maxInFlight {
			inFlightMu.Unlock()
			writeRateLimitExceeded(c, time.Second)
			return
		}
		inFlightByIP[ip]++
		inFlightMu.Unlock()
		defer func() {
			inFlightMu.Lock()
			if cur := inFlightByIP[ip] - 1; cur <= 0 {
				delete(inFlightByIP, ip)
			} else {
				inFlightByIP[ip] = cur
			}
			inFlightMu.Unlock()
		}()

		secondary := ""
		if cfg.SecondaryKeyFunc != nil {
			secondary = strings.ToLower(strings.TrimSpace(cfg.SecondaryKeyFunc(c)))
		}

		shortKey := fmt.Sprintf("ak:rl:%s:fail_short:ip:%s", cfg.Prefix, ip)
		longKey := fmt.Sprintf("ak:rl:%s:fail_long:ip:%s", cfg.Prefix, ip)
		secKey := ""
		if secondary != "" {
			secKey = fmt.Sprintf("ak:rl:%s:fail_sec:%s", cfg.Prefix, secondary)
		}

		if cfg.FailShortLimit > 0 && cfg.FailShortWindow > 0 {
			if cnt, ttl := store.getCountAndTTL(ctx, shortKey); cnt >= int64(cfg.FailShortLimit) {
				writeRateLimitExceeded(c, ttl)
				return
			}
		}
		if cfg.FailLongLimit > 0 && cfg.FailLongWindow > 0 {
			if cnt, ttl := store.getCountAndTTL(ctx, longKey); cnt >= int64(cfg.FailLongLimit) {
				writeRateLimitExceeded(c, ttl)
				return
			}
		}
		if secKey != "" && cfg.SecondaryFailLimit > 0 && cfg.SecondaryFailWindow > 0 {
			if cnt, ttl := store.getCountAndTTL(ctx, secKey); cnt >= int64(cfg.SecondaryFailLimit) {
				writeRateLimitExceeded(c, ttl)
				return
			}
		}

		validKey := fmt.Sprintf("ak:rl:%s:valid:ip:%s", cfg.Prefix, ip)
		if cnt, ttl := store.incrWithTTL(ctx, validKey, time.Minute); cnt > int64(cfg.ValidLimitPerMin) {
			writeRateLimitExceeded(c, ttl)
			return
		}

		c.Next()

		if isFailure(c.Writer.Status()) {
			if cfg.FailShortLimit > 0 && cfg.FailShortWindow > 0 {
				store.incrWithTTL(ctx, shortKey, cfg.FailShortWindow)
			}
			if cfg.FailLongLimit > 0 && cfg.FailLongWindow > 0 {
				store.incrWithTTL(ctx, longKey, cfg.FailLongWindow)
			}
			if secKey != "" && cfg.SecondaryFailLimit > 0 && cfg.SecondaryFailWindow > 0 {
				store.incrWithTTL(ctx, secKey, cfg.SecondaryFailWindow)
			}
		}
	}
}

// PeekJSONUsername safely reads and restores the request body (up to 64 KB) to extract
// the "username" field for per-account failure rate limiting on POST /login.
func PeekJSONUsername(c *gin.Context) string {
	if c == nil || c.Request == nil || c.Request.Body == nil {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if err != nil {
		return ""
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	var body struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(body.Username))
}

// UserOrIPKey extracts authenticated user_id, student_id (for token-session students),
// or username when available, falling back to ClientIP.
func UserOrIPKey(c *gin.Context) string {
	if uid, ok := c.Get("user_id"); ok {
		if s, ok := uid.(string); ok && strings.TrimSpace(s) != "" {
			return "uid:" + strings.TrimSpace(s)
		}
	}
	if sid, ok := c.Get("student_id"); ok {
		if s, ok := sid.(string); ok && strings.TrimSpace(s) != "" {
			return "stu:" + strings.TrimSpace(s)
		}
	}
	if uname, ok := c.Get("username"); ok {
		if s, ok := uname.(string); ok && strings.TrimSpace(s) != "" {
			return "usr:" + strings.ToLower(strings.TrimSpace(s))
		}
	}
	return "ip:" + strings.TrimSpace(c.ClientIP())
}

// LoginRateLimiter builds the SEC-11 NAT-safe login rate limiter:
// - 10 failed logins/min/IP
// - 15 failed logins/15m/username
// - 120 valid logins/min/IP (supports 40+ concurrent school lab logins)
func LoginRateLimiter(store *RateLimitStore) gin.HandlerFunc {
	return FailureWeightedRateLimiter(FailureLimiterConfig{
		Store:               store,
		Prefix:              "login",
		ValidLimitPerMin:    120,
		FailShortLimit:      10,
		FailShortWindow:     time.Minute,
		SecondaryKeyFunc:    PeekJSONUsername,
		SecondaryFailLimit:  15,
		SecondaryFailWindow: 15 * time.Minute,
	})
}

// StudentTokenRedeemRateLimiter builds the SEC-11 NAT-safe student token redeem limiter:
// - 5 failed redemptions/min/IP
// - 20 failed redemptions/15m/IP -> 15m cooldown
// - 150 valid redemptions/min/IP (supports 40+ students redeeming simultaneously behind one school NAT IP)
func StudentTokenRedeemRateLimiter(store *RateLimitStore) gin.HandlerFunc {
	return FailureWeightedRateLimiter(FailureLimiterConfig{
		Store:            store,
		Prefix:           "student_token_redeem",
		ValidLimitPerMin: 150,
		FailShortLimit:   5,
		FailShortWindow:  time.Minute,
		FailLongLimit:    20,
		FailLongWindow:   15 * time.Minute,
	})
}

// RefreshRateLimiter builds the SEC-11 refresh token limiter (30 req/min/IP).
func RefreshRateLimiter(store *RateLimitStore) gin.HandlerFunc {
	return WindowRateLimiter(store, "refresh", 30, time.Minute, nil)
}

// MediaUploadRateLimiter builds the SEC-11 media upload limiter (30 req/min/user-or-IP).
func MediaUploadRateLimiter(store *RateLimitStore) gin.HandlerFunc {
	return WindowRateLimiter(store, "media_upload", 30, time.Minute, UserOrIPKey)
}

// CBTAutosaveRateLimiter builds a NAT-safe per-attempt CBT autosave limiter
// (60 req/min/attempt_id) so 300+ students behind 1 school IP never throttle each other.
func CBTAutosaveRateLimiter(store *RateLimitStore) gin.HandlerFunc {
	return WindowRateLimiter(store, "cbt_autosave", 60, time.Minute, func(c *gin.Context) string {
		if id := strings.TrimSpace(c.Param("id")); id != "" {
			return "att:" + id
		}
		return UserOrIPKey(c)
	})
}

// GradebookDescriptionRateLimiter builds a per-user limiter (10 req/min/user)
// for gradebook competency description generation endpoints (F3-AUD-07).
func GradebookDescriptionRateLimiter(store *RateLimitStore) gin.HandlerFunc {
	return WindowRateLimiter(store, "gradebook_desc_gen", 10, time.Minute, UserOrIPKey)
}

// ExportJobRateLimiter builds a per-user limiter (10 req/min/user)
// for bulk report ZIP and leger Excel background export enqueue endpoints (F4-SEC-05).
func ExportJobRateLimiter(store *RateLimitStore) gin.HandlerFunc {
	return WindowRateLimiter(store, "export_job", 10, time.Minute, UserOrIPKey)
}

// PaymentWebhookRateLimiter limits public payment gateway webhooks to 60 req/min/IP.
func PaymentWebhookRateLimiter(store *RateLimitStore) gin.HandlerFunc {
	return WindowRateLimiter(store, "payment_webhook", 60, time.Minute, nil)
}

// RateLimiter preserves backward compatibility with token-bucket rate limiting while returning JSON 429 + Retry-After.
func RateLimiter(r rate.Limit, b int) gin.HandlerFunc {
	type clientLimiter struct {
		limiter  *rate.Limiter
		lastSeen time.Time
	}

	var mu sync.Mutex
	limiters := map[string]*clientLimiter{}

	getLimiter := func(ip string) *rate.Limiter {
		mu.Lock()
		defer mu.Unlock()

		if cl, ok := limiters[ip]; ok {
			cl.lastSeen = time.Now()
			return cl.limiter
		}

		l := rate.NewLimiter(r, b)
		limiters[ip] = &clientLimiter{limiter: l, lastSeen: time.Now()}
		return l
	}

	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			cutoff := time.Now().Add(-30 * time.Minute)
			mu.Lock()
			for ip, cl := range limiters {
				if cl.lastSeen.Before(cutoff) {
					delete(limiters, ip)
				}
			}
			mu.Unlock()
		}
	}()

	return func(c *gin.Context) {
		ip := c.ClientIP()
		limiter := getLimiter(ip)
		if !limiter.AllowN(time.Now(), 1) {
			writeRateLimitExceeded(c, 60*time.Second)
			return
		}
		c.Next()
	}
}
