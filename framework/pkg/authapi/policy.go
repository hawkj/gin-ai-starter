package authapi

import (
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	userStatusActive  = 1
	userStatusBanned  = 2
	maxOTPAttempts    = 8
	maxPendingBody    = 1 << 20
)

// NormalizeEmail applies doc §11.9.18 (trim + full-string ASCII-style lower; ASCII domain only in v1).
func NormalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// ValidateEmailFormat rejects clearly invalid addresses (after normalize).
func ValidateEmailFormat(norm string) bool {
	if norm == "" || len(norm) > 320 {
		return false
	}
	if _, err := mail.ParseAddress(norm); err != nil {
		return false
	}
	at := strings.LastIndex(norm, "@")
	if at <= 0 || at == len(norm)-1 {
		return false
	}
	return true
}

// ValidatePasswordPolicy enforces doc §11.9.7 / §11.6: min 12 runes, max 72 UTF-8 bytes, 3 of 4 classes.
func ValidatePasswordPolicy(password string) error {
	if utf8.RuneCountInString(password) < 12 {
		return errPasswordPolicy
	}
	if len([]byte(password)) > 72 {
		return errPasswordPolicy
	}
	var upper, lower, digit, symbol bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r) && unicode.IsLetter(r):
			upper = true
		case unicode.IsLower(r) && unicode.IsLetter(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			symbol = true
		}
	}
	n := 0
	if upper {
		n++
	}
	if lower {
		n++
	}
	if digit {
		n++
	}
	if symbol {
		n++
	}
	if n < 3 {
		return errPasswordPolicy
	}
	return nil
}

// DummyBcryptHash returns a bcrypt hash at the given cost for timing alignment (login missing user).
func DummyBcryptHash(cost int) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte("unused-login-timing-alignment-dummy-v1!Aa1#"), cost)
}
