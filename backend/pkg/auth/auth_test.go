package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt"
	"github.com/stretchr/testify/assert"
)

func TestHashPassword(t *testing.T) {
	password := "1234"
	hashedPassword, err := HashPassword(password)
	assert.Nil(t, err)
	assert.NotEmpty(t, hashedPassword)
}

func TestGenerateToken(t *testing.T) {
	user := "chud"
	token, err := GenerateToken(user, "guru", nil)
	assert.Nil(t, err)
	assert.NotEmpty(t, token)
}

func TestGenerateRandomKey(t *testing.T) {
	randomKey := GenerateRandomKey()
	assert.NotEmpty(t, randomKey)
	assert.Len(t, randomKey, 44)
}

func TestLoadJwtKeyFromEnv_Fallback(t *testing.T) {
	t.Run("prefers_JWT_SECRET_KEY_over_JWT_SECRET", func(t *testing.T) {
		t.Setenv("JWT_SECRET_KEY", "primary-secret")
		t.Setenv("JWT_SECRET", "fallback-secret")
		assert.Equal(t, []byte("primary-secret"), LoadJwtKeyFromEnv())
	})

	t.Run("falls_back_to_JWT_SECRET_when_JWT_SECRET_KEY_empty", func(t *testing.T) {
		t.Setenv("JWT_SECRET_KEY", "")
		t.Setenv("JWT_SECRET", "fallback-secret")
		assert.Equal(t, []byte("fallback-secret"), LoadJwtKeyFromEnv())
	})

	t.Run("falls_back_when_JWT_SECRET_KEY_is_whitespace", func(t *testing.T) {
		t.Setenv("JWT_SECRET_KEY", "   ")
		t.Setenv("JWT_SECRET", "fallback-secret")
		assert.Equal(t, []byte("fallback-secret"), LoadJwtKeyFromEnv())
	})

	t.Run("returns_nil_when_both_unset", func(t *testing.T) {
		t.Setenv("JWT_SECRET_KEY", "")
		t.Setenv("JWT_SECRET", "")
		assert.Nil(t, LoadJwtKeyFromEnv())
	})
}

func TestValidateJwtKey_ProductionEnforcement(t *testing.T) {
	origKey := JwtKey
	origMode := gin.Mode()
	t.Cleanup(func() {
		JwtKey = origKey
		gin.SetMode(origMode)
	})

	t.Run("fails_in_release_mode_when_empty", func(t *testing.T) {
		JwtKey = nil
		t.Setenv("JWT_SECRET_KEY", "")
		t.Setenv("JWT_SECRET", "")
		t.Setenv("ENV", "")
		gin.SetMode(gin.ReleaseMode)

		err := ValidateJwtKey()
		assert.Error(t, err)
	})

	t.Run("fails_when_ENV_production_and_empty", func(t *testing.T) {
		JwtKey = nil
		t.Setenv("JWT_SECRET_KEY", "")
		t.Setenv("JWT_SECRET", "")
		t.Setenv("ENV", "production")
		gin.SetMode(gin.TestMode)

		err := ValidateJwtKey()
		assert.Error(t, err)
	})

	t.Run("succeeds_in_release_mode_via_JWT_SECRET_fallback", func(t *testing.T) {
		JwtKey = nil
		t.Setenv("JWT_SECRET_KEY", "")
		t.Setenv("JWT_SECRET", "prod-secret-from-docker-compose")
		t.Setenv("ENV", "production")
		gin.SetMode(gin.ReleaseMode)

		err := ValidateJwtKey()
		assert.NoError(t, err)
		assert.Equal(t, []byte("prod-secret-from-docker-compose"), JwtKey)
	})

	t.Run("allows_empty_in_test_mode_non_production", func(t *testing.T) {
		JwtKey = nil
		t.Setenv("JWT_SECRET_KEY", "")
		t.Setenv("JWT_SECRET", "")
		t.Setenv("ENV", "test")
		gin.SetMode(gin.TestMode)

		err := ValidateJwtKey()
		assert.NoError(t, err)
	})
}

func TestParseRefreshToken_SigningMethodValidation(t *testing.T) {
	origKey := JwtKey
	t.Cleanup(func() { JwtKey = origKey })
	JwtKey = []byte("refresh-test-secret-32-chars-long")
	t.Setenv("REFRESH_JWT_SECRET_KEY", "")

	t.Run("accepts_valid_HS256_refresh_token", func(t *testing.T) {
		tokStr, err := GenerateRefreshToken("guru1", "guru", nil)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		claims, err := ParseRefreshToken(tokStr)
		if !assert.NoError(t, err) {
			t.FailNow()
		}
		assert.Equal(t, "guru1", claims.Username)
		assert.Equal(t, "refresh", claims.Subject)
	})

	t.Run("rejects_alg_none_token", func(t *testing.T) {
		claims := &Claims{
			Username: "attacker",
			Role:     "super_admin",
			StandardClaims: jwt.StandardClaims{
				ExpiresAt: time.Now().Add(time.Hour).Unix(),
				Subject:   "refresh",
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
		tokStr, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		parsed, err := ParseRefreshToken(tokStr)
		assert.Error(t, err)
		assert.Nil(t, parsed)
	})

	t.Run("rejects_non_HMAC_RS256_token", func(t *testing.T) {
		privKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		claims := &Claims{
			Username: "attacker",
			Role:     "super_admin",
			StandardClaims: jwt.StandardClaims{
				ExpiresAt: time.Now().Add(time.Hour).Unix(),
				Subject:   "refresh",
			},
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		tokStr, err := tok.SignedString(privKey)
		if !assert.NoError(t, err) {
			t.FailNow()
		}

		parsed, err := ParseRefreshToken(tokStr)
		assert.Error(t, err)
		assert.Nil(t, parsed)
	})
}

func TestGenerateOpaqueRefreshToken_And_HashRefreshToken(t *testing.T) {
	seen := make(map[string]struct{})
	for i := 0; i < 32; i++ {
		tok, err := GenerateOpaqueRefreshToken()
		if !assert.NoError(t, err) {
			t.FailNow()
		}
		assert.True(t, strings.HasPrefix(tok, RefreshTokenPrefix), "token must start with %s", RefreshTokenPrefix)
		// 32 bytes in unpadded base64url = 43 chars + 4 chars prefix = 47 chars
		assert.Len(t, tok, 47)
		assert.NotContains(t, tok, "=")
		assert.NotContains(t, tok, "+")
		assert.NotContains(t, tok, "/")

		_, dup := seen[tok]
		assert.False(t, dup, "tokens must be unique")
		seen[tok] = struct{}{}

		hash := HashRefreshToken(tok)
		assert.Len(t, hash, 64)
		assert.Equal(t, strings.ToLower(hash), hash)
		expected := sha256.Sum256([]byte(tok))
		assert.Equal(t, hex.EncodeToString(expected[:]), hash)
		assert.NotEqual(t, tok, hash)
	}

	assert.Equal(t, HashRefreshToken("ert_abc"), HashRefreshToken("ert_abc"))
	assert.NotEqual(t, HashRefreshToken("ert_abc"), HashRefreshToken("ert_abd"))
}
