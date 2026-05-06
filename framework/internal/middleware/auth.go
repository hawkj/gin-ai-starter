package middleware

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
	"github.com/brick/gin-ai-starter/framework/internal/jwtaccess"
)

type authCtxKey string

const subjectCtxKey authCtxKey = "auth_subject"

// SubjectFromGin returns the JWT sub (user UUID string) set by BearerAuth.
func SubjectFromGin(c *gin.Context) (string, bool) {
	if c == nil {
		return "", false
	}
	v, ok := c.Get(string(subjectCtxKey))
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	if !ok || s == "" {
		return "", false
	}
	return s, true
}

// SubjectFromContext returns the authenticated subject from request context.
func SubjectFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	v := ctx.Value(subjectCtxKey)
	s, ok := v.(string)
	if !ok || s == "" {
		return "", false
	}
	return s, true
}

// BearerAuth enforces Authorization: Bearer <access_jwt> for /api/v1/* except the anonymous list (doc §11.9.20).
func BearerAuth(app *appctx.AppContext) gin.HandlerFunc {
	secret := []byte(app.Config.JWT.Secret)
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		method := c.Request.Method
		if !strings.HasPrefix(path, "/api/v1/") {
			c.Next()
			return
		}
		if isAnonymousAPIV1(method, path) {
			c.Next()
			return
		}

		raw, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeUnauthenticated, i18n.MsgUnauthenticated)
			c.Abort()
			return
		}

		claims, err := jwtaccess.ParseAccessHS256(secret, raw)
		if err != nil {
			i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
			c.Abort()
			return
		}

		var row struct {
			TV     int64 `db:"token_version"`
			Status int   `db:"status"`
		}
		err = app.DB.GetContext(c.Request.Context(), &row,
			`SELECT token_version, status FROM users WHERE uuid = $1::uuid`, claims.Subject)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
			} else {
				i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
			}
			c.Abort()
			return
		}
		if row.Status != 1 {
			i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusForbidden, i18n.CodeAccountDisabled, i18n.MsgAccountDisabled)
			c.Abort()
			return
		}
		if row.TV != claims.TV {
			i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeSessionRevoked, i18n.MsgSessionRevoked)
			c.Abort()
			return
		}

		c.Set(string(subjectCtxKey), claims.Subject)
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), subjectCtxKey, claims.Subject))
		c.Next()
	}
}

func bearerToken(h string) (token string, ok bool) {
	h = strings.TrimSpace(h)
	const prefix = "Bearer "
	if len(h) < len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	t := strings.TrimSpace(h[len(prefix):])
	if t == "" {
		return "", false
	}
	return t, true
}

func isAnonymousAPIV1(method, path string) bool {
	m := strings.ToUpper(strings.TrimSpace(method))
	switch path {
	case "/api/v1/register":
		return m == "POST"
	case "/api/v1/register/verify":
		return m == "POST"
	case "/api/v1/auth/login":
		return m == "POST"
	case "/api/v1/auth/refresh":
		return m == "POST"
	case "/api/v1/auth/logout":
		return m == "POST"
	default:
		return false
	}
}
