package authapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/httputil"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
	"github.com/brick/gin-ai-starter/framework/internal/jwtaccess"
	"github.com/brick/gin-ai-starter/framework/pkg/uuidv7"
)

// VerifyPost handles POST /api/v1/register/verify (doc §11.9.24).
func VerifyPost(c *gin.Context, app *appctx.AppContext) {
	var body struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !readJSONBody(c, app, &body) {
		return
	}

	normEmail := NormalizeEmail(body.Email)
	if !ValidateEmailFormat(normEmail) {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}
	code := strings.TrimSpace(body.Code)
	if len(code) != 6 || !sixDigits(code) {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}

	ctx := c.Request.Context()
	key := pendingRegistrationKey(app.Config.Registration.PendingRedisKeyPrefix, normEmail)
	vals, err := app.Redis.HGetAll(ctx, key).Result()
	if err != nil || len(vals) == 0 {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}

	attempts, _ := strconv.Atoi(vals["attempts"])
	if attempts >= maxOTPAttempts {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}
	storedHash := vals["verification_code_hash"]
	pwHash := vals["password_hash"]
	if storedHash == "" || pwHash == "" {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}

	if !ConstantTimeOTPHash(storedHash, app.Config.Registration.OTPPepper, normEmail, code) {
		_ = app.Redis.HIncrBy(ctx, key, "attempts", 1).Err()
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}

	uid, err := uuidv7.New()
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	sub := uid.String()

	tx, err := app.DB.BeginTxx(ctx, nil)
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO users (uuid, email, password_hash, status, token_version) VALUES ($1::uuid, $2, $3, $4, 1)`,
		sub, normEmail, pwHash, userStatusActive,
	)
	if err != nil {
		_ = tx.Rollback()
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
			return
		}
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	if err := tx.Commit(); err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}

	secret := []byte(app.Config.JWT.Secret)
	jti, err := jwtaccess.NewJTI()
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	access, err := jwtaccess.SignAccessHS256(secret, sub, 1, app.Config.JWT.AccessTTLSec)
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	refresh, err := jwtaccess.SignRefreshHS256(secret, sub, 1, jti, app.Config.JWT.RefreshTTLSec)
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}

	rTTL := time.Duration(app.Config.JWT.RefreshTTLSec) * time.Second
	if err := app.Redis.Set(ctx, refreshCurKey(sub), jti, rTTL).Err(); err != nil {
		app.Logger.ErrorContext(ctx, "redis SET refresh:cur after verify", "error", err)
	}

	delPendingWithRetry(ctx, app, key)

	data := gin.H{
		"access_token":  access,
		"refresh_token":   refresh,
		"token_type":      "Bearer",
		"expires_in":      app.Config.JWT.AccessTTLSec,
		"user":            gin.H{"uuid": sub, "email": normEmail},
	}
	httputil.JSONOK(c, data)
}

func sixDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func delPendingWithRetry(ctx context.Context, app *appctx.AppContext, key string) {
	for i := 0; i < 3; i++ {
		if err := app.Redis.Del(ctx, key).Err(); err == nil {
			return
		}
		app.Logger.ErrorContext(ctx, "redis DEL pending failed", "key", key, "attempt", i+1)
		time.Sleep(10 * time.Millisecond)
	}
}

// use sqlx.Tx - BeginTxx returns *sqlx.Tx - need not import sqlx for type only - remove unused sqlx import if only BeginTxx on DB
