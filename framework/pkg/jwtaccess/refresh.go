package jwtaccess

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrWrongRefreshType means typ is not "refresh".
var ErrWrongRefreshType = errors.New("jwtaccess: typ is not refresh")

// RefreshClaims is the HS256 refresh token payload (doc §11.9.11).
type RefreshClaims struct {
	jwt.RegisteredClaims
	Typ string `json:"typ"`
	TV  int64  `json:"tv"`
	JTI string `json:"jti"`
}

// NewJTI returns a high-entropy opaque jti (hex(16 random bytes)).
func NewJTI() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// SignAccessHS256 issues an access JWT (typ=access).
func SignAccessHS256(secret []byte, sub string, tv int64, ttlSec int) (string, error) {
	now := time.Now()
	ttl := time.Duration(ttlSec) * time.Second
	claims := AccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		Typ: "access",
		TV:  tv,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, &claims).SignedString(secret)
}

// SignRefreshHS256 issues a refresh JWT (typ=refresh, includes jti).
func SignRefreshHS256(secret []byte, sub string, tv int64, jti string, ttlSec int) (string, error) {
	now := time.Now()
	ttl := time.Duration(ttlSec) * time.Second
	claims := RefreshClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		Typ: "refresh",
		TV:  tv,
		JTI: jti,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, &claims).SignedString(secret)
}

// ParseRefreshHS256 validates a refresh JWT (HS256, typ=refresh, jti, sub).
func ParseRefreshHS256(secret []byte, raw string) (*RefreshClaims, error) {
	var claims RefreshClaims
	tok, err := jwt.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method %v", t.Header["alg"])
		}
		return secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, err
	}
	if !tok.Valid {
		return nil, jwt.ErrTokenInvalidClaims
	}
	if claims.Typ != "refresh" {
		return nil, ErrWrongRefreshType
	}
	if claims.Subject == "" || claims.JTI == "" {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return &claims, nil
}
