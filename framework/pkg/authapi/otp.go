package authapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/big"
)

// OTPMessage builds the HMAC message for doc §11.9.23.
func OTPMessage(normalizedEmail, otp string) string {
	return "v1:" + normalizedEmail + ":" + otp
}

// HashOTP returns lowercase hex HMAC-SHA256(pepper, message).
func HashOTP(pepper, normalizedEmail, otp string) string {
	msg := OTPMessage(normalizedEmail, otp)
	mac := hmac.New(sha256.New, []byte(pepper))
	_, _ = mac.Write([]byte(msg))
	return hex.EncodeToString(mac.Sum(nil))
}

// ConstantTimeOTPHash compares stored hex with computed hash.
func ConstantTimeOTPHash(storedHex, pepper, normalizedEmail, otp string) bool {
	got := HashOTP(pepper, normalizedEmail, otp)
	if len(got) != len(storedHex) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(storedHex)) == 1
}

// GenerateOTP6 returns a 6-digit string including leading zeros (doc §11.9.3).
func GenerateOTP6() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
