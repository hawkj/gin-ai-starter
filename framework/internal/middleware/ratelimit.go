package middleware

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/authapi"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
)

// RateLimit applies Redis fixed-window limits to register/verify/auth POST routes (doc §11.9.5).
func RateLimit(app *appctx.AppContext) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodPost {
			c.Next()
			return
		}
		var rewind []byte
		switch c.Request.URL.Path {
		case "/api/v1/register":
			rewind = rateRegister(c, app)
		case "/api/v1/register/verify":
			rewind = rateVerify(c, app)
		case "/api/v1/auth/login":
			rewind = rateLogin(c, app)
		case "/api/v1/auth/refresh":
			rewind = rateRefresh(c, app)
		case "/api/v1/auth/logout":
			rewind = rateLogout(c, app)
		default:
			c.Next()
			return
		}
		if rewind != nil {
			c.Request.Body = io.NopCloser(bytes.NewReader(rewind))
		}
		if c.IsAborted() {
			return
		}
		c.Next()
	}
}

func readBodyForRL(c *gin.Context, app *appctx.AppContext) []byte {
	maxB := int64(authapi.MaxPendingBody() + 1)
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxB))
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		c.Abort()
		return nil
	}
	if len(body) > authapi.MaxPendingBody() {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidRequest, i18n.MsgInvalidRequest)
		c.Abort()
		return nil
	}
	return body
}

func rateRegister(c *gin.Context, app *appctx.AppContext) []byte {
	body := readBodyForRL(c, app)
	if body == nil {
		return nil
	}
	var p struct {
		Email string `json:"email"`
	}
	_ = json.Unmarshal(body, &p)
	rl := app.Config.RateLimit
	ip := c.ClientIP()
	ctx := c.Request.Context()
	if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("register", "ip", ip, rl.RegisterPerIPWindowSec), rl.RegisterPerIPWindowSec, rl.RegisterPerIPMax) {
		reject429(c, app, rl.RegisterPerIPWindowSec)
		return body
	}
	email := strings.ToLower(strings.TrimSpace(p.Email))
	if email != "" {
		if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("register", "email", email, rl.RegisterPerEmailWindowSec), rl.RegisterPerEmailWindowSec, rl.RegisterPerEmailMax) {
			reject429(c, app, rl.RegisterPerEmailWindowSec)
			return body
		}
	}
	return body
}

func rateVerify(c *gin.Context, app *appctx.AppContext) []byte {
	body := readBodyForRL(c, app)
	if body == nil {
		return nil
	}
	var p struct {
		Email string `json:"email"`
	}
	_ = json.Unmarshal(body, &p)
	rl := app.Config.RateLimit
	ip := c.ClientIP()
	ctx := c.Request.Context()
	if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("verify", "ip", ip, rl.VerifyPerIPWindowSec), rl.VerifyPerIPWindowSec, rl.VerifyPerIPMax) {
		reject429(c, app, rl.VerifyPerIPWindowSec)
		return body
	}
	email := strings.ToLower(strings.TrimSpace(p.Email))
	if email != "" {
		if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("verify", "email", email, rl.VerifyPerEmailWindowSec), rl.VerifyPerEmailWindowSec, rl.VerifyPerEmailMax) {
			reject429(c, app, rl.VerifyPerEmailWindowSec)
			return body
		}
	}
	return body
}

func rateLogin(c *gin.Context, app *appctx.AppContext) []byte {
	body := readBodyForRL(c, app)
	if body == nil {
		return nil
	}
	var p struct {
		Email string `json:"email"`
	}
	_ = json.Unmarshal(body, &p)
	rl := app.Config.RateLimit
	ip := c.ClientIP()
	ctx := c.Request.Context()
	if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("auth_login", "ip", ip, rl.AuthLoginPerIPWindowSec), rl.AuthLoginPerIPWindowSec, rl.AuthLoginPerIPMax) {
		reject429(c, app, rl.AuthLoginPerIPWindowSec)
		return body
	}
	email := strings.ToLower(strings.TrimSpace(p.Email))
	if email != "" {
		if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("auth_login", "email", email, rl.AuthLoginPerEmailWindowSec), rl.AuthLoginPerEmailWindowSec, rl.AuthLoginPerEmailMax) {
			reject429(c, app, rl.AuthLoginPerEmailWindowSec)
			return body
		}
	}
	return body
}

func rateRefresh(c *gin.Context, app *appctx.AppContext) []byte {
	body := readBodyForRL(c, app)
	if body == nil {
		return nil
	}
	var p struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.Unmarshal(body, &p)
	rl := app.Config.RateLimit
	ip := c.ClientIP()
	ctx := c.Request.Context()
	if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("auth_refresh", "ip", ip, rl.AuthRefreshPerIPWindowSec), rl.AuthRefreshPerIPWindowSec, rl.AuthRefreshPerIPMax) {
		reject429(c, app, rl.AuthRefreshPerIPWindowSec)
		return body
	}
	if sub := unsafeJWTSub(p.RefreshToken); sub != "" {
		if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("auth_refresh", "sub", sub, rl.AuthRefreshPerSubWindowSec), rl.AuthRefreshPerSubWindowSec, rl.AuthRefreshPerSubMax) {
			reject429(c, app, rl.AuthRefreshPerSubWindowSec)
			return body
		}
	}
	return body
}

func rateLogout(c *gin.Context, app *appctx.AppContext) []byte {
	body := readBodyForRL(c, app)
	if body == nil {
		return nil
	}
	rl := app.Config.RateLimit
	ip := c.ClientIP()
	ctx := c.Request.Context()
	if !fixedWindowAllow(ctx, app.Redis, authapi.RateLimitKey("auth_logout", "ip", ip, rl.AuthLogoutPerIPWindowSec), rl.AuthLogoutPerIPWindowSec, rl.AuthLogoutPerIPMax) {
		reject429(c, app, rl.AuthLogoutPerIPWindowSec)
		return body
	}
	return body
}

func fixedWindowAllow(ctx context.Context, rdb *redis.Client, key string, windowSec, max int) bool {
	if windowSec <= 0 || max <= 0 {
		return true
	}
	n, err := rdb.Incr(ctx, key).Result()
	if err != nil {
		return true
	}
	if n == 1 {
		_ = rdb.Expire(ctx, key, time.Duration(windowSec)*time.Second).Err()
	}
	return int(n) <= max
}

// unsafeJWTSub decodes JWT payload without verification (rate-limit sub bucket only).
func unsafeJWTSub(raw string) string {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(payload, &m) != nil {
		return ""
	}
	s, _ := m["sub"].(string)
	return strings.TrimSpace(s)
}

func reject429(c *gin.Context, app *appctx.AppContext, windowSec int) {
	now := time.Now().Unix()
	rem := windowSec - int(now%int64(windowSec))
	if rem <= 0 {
		rem = windowSec
	}
	c.Header("Retry-After", strconv.Itoa(rem))
	i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusTooManyRequests, i18n.CodeRateLimited, i18n.MsgRateLimited)
	c.Abort()
}
