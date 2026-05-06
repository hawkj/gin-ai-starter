package i18n

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Stable API error codes (machine-readable). Pair each with a message key in locale JSON.
const (
	CodeMissingUID         = "missing_uid"
	CodeRateLimited        = "rate_limited"
	CodeInvalidPassword    = "invalid_password"
	CodeInvalidEmail       = "invalid_email"
	CodeVerificationFailed = "verification_failed"
	CodeSessionRevoked     = "session_revoked"
	CodeInvalidCredentials = "invalid_credentials"
	CodeAccountDisabled    = "account_disabled"
	CodeInvalidToken       = "invalid_token"
	CodeInvalidRequest     = "invalid_request"
	CodeUnauthenticated    = "unauthenticated"
)

const (
	MsgMissingUID         = "error.missing_uid"
	MsgInternal           = "error.internal"
	MsgRateLimited        = "error.rate_limited"
	MsgInvalidPassword    = "error.invalid_password"
	MsgInvalidEmail       = "error.invalid_email"
	MsgVerificationFailed = "error.verification_failed"
	MsgSessionRevoked     = "error.session_revoked"
	MsgInvalidCredentials = "error.invalid_credentials"
	MsgAccountDisabled    = "error.account_disabled"
	MsgInvalidToken       = "error.invalid_token"
	MsgInvalidRequest     = "error.invalid_request"
	MsgUnauthenticated    = "error.unauthenticated"
)

// LocaleFromGin returns the locale stored by LocaleMiddleware, or fallback.
func LocaleFromGin(c *gin.Context, fallback string) string {
	if c == nil {
		return NormalizeLocale(fallback)
	}
	v, ok := c.Get(ContextLocaleKey)
	if !ok {
		return NormalizeLocale(fallback)
	}
	s, ok := v.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return NormalizeLocale(fallback)
	}
	return NormalizeLocale(s)
}

// JSONError writes a consistent JSON body: {"error":{"code","message"}}.
func JSONError(c *gin.Context, bundle *Bundle, defaultLocale string, httpStatus int, code, messageKey string) {
	loc := LocaleFromGin(c, defaultLocale)
	msg := bundle.Lookup(loc, messageKey)
	if msg == messageKey {
		msg = code
	}
	c.JSON(httpStatus, gin.H{
		"error": gin.H{
			"code":    code,
			"message": msg,
		},
	})
}

// JSONInternal is a shorthand for 500 + generic internal message.
func JSONInternal(c *gin.Context, bundle *Bundle, defaultLocale string) {
	JSONError(c, bundle, defaultLocale, http.StatusInternalServerError, "internal", MsgInternal)
}
