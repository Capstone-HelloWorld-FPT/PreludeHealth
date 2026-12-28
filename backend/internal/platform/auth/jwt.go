package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// RefreshCookieName differs from the old Rust backend's prelude_refresh_token on purpose. Browsers still hold that one, on
// another path, and would send both under one name.
const RefreshCookieName = "prelude_session"

type Claims struct {
	jwt.RegisteredClaims
	AccountID int64 `json:"uid"`
	SessionID int64 `json:"sid"`
}

type TokenIssuer struct {
	Secret        string
	AccessTTL     time.Duration
	RefreshTTL    time.Duration
	SecureCookies bool
}

func (t *TokenIssuer) IssueAccessToken(accountID, sessionID int64, now time.Time) (string, time.Time, error) {
	exp := now.Add(t.AccessTTL)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(accountID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
		AccountID: accountID,
		SessionID: sessionID,
	})
	signed, err := tok.SignedString([]byte(t.Secret))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("auth: sign access token: %w", err)
	}
	return signed, exp, nil
}

func (t *TokenIssuer) ParseAccessToken(raw string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(raw, &Claims{}, func(*jwt.Token) (any, error) {
		return []byte(t.Secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, errors.New("auth: invalid token claims")
	}
	return claims, nil
}

func GenerateOpaqueToken() (plain, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	plain = base64.RawURLEncoding.EncodeToString(buf)
	return plain, HashToken(plain), nil
}

// GenerateOTP returns a cryptographically random 6-digit numeric code and its SHA-256 hex digest.
func GenerateOTP() (plain, hash string, err error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", "", err
	}
	plain = fmt.Sprintf("%06d", n.Int64())
	return plain, HashToken(plain), nil
}

func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func (t *TokenIssuer) RefreshCookie(plain string, expiresAt time.Time) http.Cookie {
	return http.Cookie{
		Name:     RefreshCookieName,
		Value:    plain,
		Path:     "/api/auth",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   t.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}

func (t *TokenIssuer) ClearRefreshCookie() http.Cookie {
	return http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     "/api/auth",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   t.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}

type RateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	// Expired buckets are dropped once a minute; otherwise every address ever tried would stay in memory.
	nextSweep time.Time
}

type bucket struct {
	count   int
	resetAt time.Time
}

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{buckets: make(map[string]*bucket)}
}

func (r *RateLimiter) Allow(key string, limit int, window time.Duration) bool {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()

	if now.After(r.nextSweep) {
		maps.DeleteFunc(r.buckets, func(_ string, b *bucket) bool { return now.After(b.resetAt) })
		r.nextSweep = now.Add(time.Minute)
	}

	b, ok := r.buckets[key]
	if !ok || now.After(b.resetAt) {
		r.buckets[key] = &bucket{count: 1, resetAt: now.Add(window)}
		return true
	}
	if b.count >= limit {
		return false
	}
	b.count++
	return true
}
