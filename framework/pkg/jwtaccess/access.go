package jwtaccess

import (
	"errors"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

// ErrWrongTokenType is returned when the JWT typ claim is not "access".
var ErrWrongTokenType = errors.New("jwtaccess: typ is not access")

// AccessClaims is the HS256 access token payload (doc §11.9.11).
type AccessClaims struct {
	jwt.RegisteredClaims
	Typ string `json:"typ"`
	TV  int64  `json:"tv"`
}

// ParseAccessHS256 validates an access JWT: HS256, signature, exp, typ=access, non-empty sub.
func ParseAccessHS256(secret []byte, raw string) (*AccessClaims, error) {
	var claims AccessClaims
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
	if claims.Typ != "access" {
		return nil, ErrWrongTokenType
	}
	if claims.Subject == "" {
		return nil, jwt.ErrTokenInvalidClaims
	}
	return &claims, nil
}
