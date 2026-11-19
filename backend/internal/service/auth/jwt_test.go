package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func newAccessTokens(clk *clock) accessTokens {
	return accessTokens{secret: testSecret, ttl: testAccessTTL, now: clk.Now}
}

func TestAccessTokenRoundTrip(t *testing.T) {
	clk := &clock{t: time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)}
	tokens := newAccessTokens(clk)

	token, expires, err := tokens.issue(42, domain.RoleAdmin)
	require.NoError(t, err)
	assert.Equal(t, clk.Now().Add(testAccessTTL), expires)

	p, err := tokens.parse(token)
	require.NoError(t, err)
	assert.Equal(t, domain.Principal{CustomerID: 42, Role: domain.RoleAdmin}, p)

	clk.Advance(testAccessTTL - time.Second)
	_, err = tokens.parse(token)
	require.NoError(t, err, "за секунду до истечения ещё действует")

	clk.Advance(2 * time.Second)
	_, err = tokens.parse(token)
	require.ErrorIs(t, err, domain.ErrTokenExpired)
	require.NotErrorIs(t, err, domain.ErrUnauthenticated)
}

func TestAccessTokenRejected(t *testing.T) {
	clk := &clock{t: time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)}
	tokens := newAccessTokens(clk)
	now := clk.Now()

	sign := func(method jwt.SigningMethod, key any, claims jwt.Claims) string {
		t.Helper()
		s, err := jwt.NewWithClaims(method, claims).SignedString(key)
		require.NoError(t, err)
		return s
	}
	claims := func(mutate func(*accessClaims)) accessClaims {
		c := accessClaims{
			Role: domain.RoleCustomer,
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer:    issuer,
				Subject:   "7",
				IssuedAt:  jwt.NewNumericDate(now),
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
			},
		}
		if mutate != nil {
			mutate(&c)
		}
		return c
	}
	valid := sign(jwt.SigningMethodHS256, testSecret, claims(nil))
	_, err := tokens.parse(valid)
	require.NoError(t, err, "контрольный токен валиден, значит отказы ниже — из-за изменений")

	tests := map[string]string{
		"garbage":       "not.a.jwt",
		"empty":         "",
		"other secret":  sign(jwt.SigningMethodHS256, []byte("another-secret-another-secret-123"), claims(nil)),
		"alg none":      sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, claims(nil)),
		"other alg":     sign(jwt.SigningMethodHS512, testSecret, claims(nil)),
		"tampered":      valid[:len(valid)-2] + "xx",
		"other issuer":  sign(jwt.SigningMethodHS256, testSecret, claims(func(c *accessClaims) { c.Issuer = "evil" })),
		"no expiration": sign(jwt.SigningMethodHS256, testSecret, claims(func(c *accessClaims) { c.ExpiresAt = nil })),
		"bad subject":   sign(jwt.SigningMethodHS256, testSecret, claims(func(c *accessClaims) { c.Subject = "abc" })),
		"zero subject":  sign(jwt.SigningMethodHS256, testSecret, claims(func(c *accessClaims) { c.Subject = "0" })),
		"huge subject":  sign(jwt.SigningMethodHS256, testSecret, claims(func(c *accessClaims) { c.Subject = "99999999999" })),
		"unknown role":  sign(jwt.SigningMethodHS256, testSecret, claims(func(c *accessClaims) { c.Role = "owner" })),
		"not yet valid": sign(jwt.SigningMethodHS256, testSecret, claims(func(c *accessClaims) {
			c.NotBefore = jwt.NewNumericDate(now.Add(time.Hour))
		})),
	}
	for name, token := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := tokens.parse(token)
			require.ErrorIs(t, err, domain.ErrUnauthenticated)
		})
	}
}
