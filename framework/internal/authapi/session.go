package authapi

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/httputil"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
	"github.com/brick/gin-ai-starter/framework/internal/jwtaccess"
)

type loginRow struct {
	UUID         string `db:"uuid"`
	PasswordHash string `db:"password_hash"`
	TV           int64  `db:"token_version"`
	Status       int    `db:"status"`
}

type sessRow struct {
	UUID   string `db:"uuid"`
	TV     int64  `db:"token_version"`
	Status int    `db:"status"`
	Email  string `db:"email"`
}

// LoginPost handles POST /api/v1/auth/login (doc §11.9.16).
func LoginPost(c *gin.Context, app *appctx.AppContext) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSONBody(c, app, &body) {
		return
	}

	normEmail := NormalizeEmail(body.Email)
	if !ValidateEmailFormat(normEmail) {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidEmail, i18n.MsgInvalidEmail)
		return
	}
	if ValidatePasswordPolicy(body.Password) != nil {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidPassword, i18n.MsgInvalidPassword)
		return
	}

	ctx := c.Request.Context()
	cost := app.Config.BcryptCost
	var row loginRow
	err := app.DB.GetContext(ctx, &row,
		`SELECT uuid::text AS uuid, password_hash, token_version, status FROM users WHERE email = $1`,
		normEmail,
	)
	if errors.Is(err, sql.ErrNoRows) {
		dh, derr := DummyBcryptHash(cost)
		if derr != nil {
			i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
			return
		}
		_ = bcrypt.CompareHashAndPassword(dh, []byte(body.Password))
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidCredentials, i18n.MsgInvalidCredentials)
		return
	}
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}

	if row.Status == userStatusBanned {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusForbidden, i18n.CodeAccountDisabled, i18n.MsgAccountDisabled)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(body.Password)) != nil {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidCredentials, i18n.MsgInvalidCredentials)
		return
	}

	if _, err := app.DB.ExecContext(ctx, `UPDATE users SET token_version = token_version + 1 WHERE uuid = $1::uuid`, row.UUID); err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	var tv int64
	if err := app.DB.GetContext(ctx, &tv, `SELECT token_version FROM users WHERE uuid = $1::uuid`, row.UUID); err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}

	secret := []byte(app.Config.JWT.Secret)
	jti, err := jwtaccess.NewJTI()
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	access, err := jwtaccess.SignAccessHS256(secret, row.UUID, tv, app.Config.JWT.AccessTTLSec)
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	refresh, err := jwtaccess.SignRefreshHS256(secret, row.UUID, tv, jti, app.Config.JWT.RefreshTTLSec)
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	rTTL := time.Duration(app.Config.JWT.RefreshTTLSec) * time.Second
	if err := app.Redis.Set(ctx, refreshCurKey(row.UUID), jti, rTTL).Err(); err != nil {
		app.Logger.ErrorContext(ctx, "redis SET refresh:cur after login", "error", err)
	}

	writeTokenOK(c, row.UUID, normEmail, access, refresh, app.Config.JWT.AccessTTLSec)
}

// RefreshPost handles POST /api/v1/auth/refresh (doc §11.9.15).
func RefreshPost(c *gin.Context, app *appctx.AppContext) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !readJSONBody(c, app, &body) {
		return
	}
	raw := strings.TrimSpace(body.RefreshToken)
	if raw == "" {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}

	secret := []byte(app.Config.JWT.Secret)
	claims, err := jwtaccess.ParseRefreshHS256(secret, raw)
	if err != nil {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}

	ctx := c.Request.Context()
	var row sessRow
	if err := app.DB.GetContext(ctx, &row,
		`SELECT uuid::text AS uuid, token_version, status, email FROM users WHERE uuid = $1::uuid`,
		claims.Subject,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
			return
		}
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	if row.Status != userStatusActive {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusForbidden, i18n.CodeAccountDisabled, i18n.MsgAccountDisabled)
		return
	}
	if row.TV != claims.TV {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeSessionRevoked, i18n.MsgSessionRevoked)
		return
	}

	cur, err := app.Redis.Get(ctx, refreshCurKey(claims.Subject)).Result()
	if err == redis.Nil || cur != claims.JTI {
		_, _ = app.DB.ExecContext(ctx, `UPDATE users SET token_version = token_version + 1 WHERE uuid = $1::uuid`, claims.Subject)
		_ = app.Redis.Del(ctx, refreshCurKey(claims.Subject)).Err()
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeSessionRevoked, i18n.MsgSessionRevoked)
		return
	}
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}

	newJTI, err := jwtaccess.NewJTI()
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	access, err := jwtaccess.SignAccessHS256(secret, claims.Subject, row.TV, app.Config.JWT.AccessTTLSec)
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	refresh, err := jwtaccess.SignRefreshHS256(secret, claims.Subject, row.TV, newJTI, app.Config.JWT.RefreshTTLSec)
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	rTTL := time.Duration(app.Config.JWT.RefreshTTLSec) * time.Second
	if err := app.Redis.Set(ctx, refreshCurKey(claims.Subject), newJTI, rTTL).Err(); err != nil {
		app.Logger.ErrorContext(ctx, "redis SET refresh:cur after refresh", "error", err)
	}

	writeTokenOK(c, claims.Subject, row.Email, access, refresh, app.Config.JWT.AccessTTLSec)
}

// LogoutPost handles POST /api/v1/auth/logout (doc §11.9.19).
func LogoutPost(c *gin.Context, app *appctx.AppContext) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !readJSONBody(c, app, &body) {
		return
	}
	raw := strings.TrimSpace(body.RefreshToken)
	if raw == "" {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}

	secret := []byte(app.Config.JWT.Secret)
	claims, err := jwtaccess.ParseRefreshHS256(secret, raw)
	if err != nil {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}

	ctx := c.Request.Context()
	var row sessRow
	if err := app.DB.GetContext(ctx, &row,
		`SELECT uuid::text AS uuid, token_version, status, email FROM users WHERE uuid = $1::uuid`,
		claims.Subject,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
			return
		}
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	if row.Status != userStatusActive {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusForbidden, i18n.CodeAccountDisabled, i18n.MsgAccountDisabled)
		return
	}

	cur, err := app.Redis.Get(ctx, refreshCurKey(claims.Subject)).Result()
	if err == redis.Nil || cur != claims.JTI {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}

	if _, err := app.DB.ExecContext(ctx, `UPDATE users SET token_version = token_version + 1 WHERE uuid = $1::uuid`, claims.Subject); err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	_ = app.Redis.Del(ctx, refreshCurKey(claims.Subject)).Err()

	httputil.JSONOK(c, gin.H{"ok": true})
}

func writeTokenOK(c *gin.Context, uuidStr, normEmail, access, refresh string, expiresIn int) {
	httputil.JSONOK(c, gin.H{
		"access_token":  access,
		"refresh_token": refresh,
		"token_type":    "Bearer",
		"expires_in":    expiresIn,
		"user":          gin.H{"uuid": uuidStr, "email": normEmail},
	})
}
