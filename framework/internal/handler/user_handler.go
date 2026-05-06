package handler

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/config"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
	"github.com/brick/gin-ai-starter/framework/internal/middleware"
	"github.com/brick/gin-ai-starter/framework/internal/model"
	mailpkg "github.com/brick/gin-ai-starter/framework/pkg/email"
	"github.com/brick/gin-ai-starter/framework/pkg/httputil"
	"github.com/brick/gin-ai-starter/framework/pkg/jwtaccess"
	"github.com/brick/gin-ai-starter/framework/pkg/uuidv7"
)

var errPasswordPolicy = errors.New("handler: password policy")

// Register handles POST /api/v1/register (doc §11.1, §11.9.4, §11.9.10).
func (h *Handler) Register(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSONBody(c, h.app, &body) {
		return
	}

	normEmail := normalizeEmail(body.Email)
	if !validateEmailFormat(normEmail) {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidEmail, i18n.MsgInvalidEmail)
		return
	}
	if validatePasswordPolicy(body.Password) != nil {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidPassword, i18n.MsgInvalidPassword)
		return
	}

	ctx := c.Request.Context()
	exists, err := h.app.Users.ExistsByEmail(ctx, normEmail)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}

	cost := h.app.Config.BcryptCost
	writePending := !exists

	var hash []byte
	if writePending {
		hash, err = bcrypt.GenerateFromPassword([]byte(body.Password), cost)
	} else {
		_, err = bcrypt.GenerateFromPassword([]byte(config.BcryptTimingDummyPasswordRegister), cost)
	}
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	if writePending {
		otp, err := generateOTP6()
		if err != nil {
			i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
			return
		}
		otpHash := hashOTP(h.app.Config.Registration.OTPPepper, normEmail, otp)
		key := pendingRegistrationKey(h.app.Config.Registration.PendingRedisKeyPrefix, normEmail)
		ttl := time.Duration(h.app.Config.Registration.PendingVerificationTTLSec) * time.Second

		if err := h.app.Redis.HSet(ctx, key, map[string]any{
			"password_hash":          string(hash),
			"verification_code_hash": otpHash,
			"attempts":               "0",
		}).Err(); err != nil {
			i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
			return
		}
		if err := h.app.Redis.Expire(ctx, key, ttl).Err(); err != nil {
			i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
			return
		}

		_ = h.app.Mail.Send(ctx, mailpkg.Message{
			To:      normEmail,
			Subject: "Your verification code",
			Body:    "Your verification code is: " + otp + "\nIt expires in a few minutes.",
		})
	}

	httputil.JSONOK(c, gin.H{"next": "verify_email"})
}

// Verify handles POST /api/v1/register/verify (doc §11.9.24).
func (h *Handler) Verify(c *gin.Context) {
	var body struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !readJSONBody(c, h.app, &body) {
		return
	}

	normEmail := normalizeEmail(body.Email)
	if !validateEmailFormat(normEmail) {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}
	code := strings.TrimSpace(body.Code)
	if len(code) != 6 || !sixDigits(code) {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}

	ctx := c.Request.Context()
	key := pendingRegistrationKey(h.app.Config.Registration.PendingRedisKeyPrefix, normEmail)
	vals, err := h.app.Redis.HGetAll(ctx, key).Result()
	if err != nil || len(vals) == 0 {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}

	attempts, _ := strconv.Atoi(vals["attempts"])
	if attempts >= config.RegistrationOTPMaxAttempts {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}
	storedHash := vals["verification_code_hash"]
	pwHash := vals["password_hash"]
	if storedHash == "" || pwHash == "" {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}

	if !constantTimeOTPHash(storedHash, h.app.Config.Registration.OTPPepper, normEmail, code) {
		_ = h.app.Redis.HIncrBy(ctx, key, "attempts", 1).Err()
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
		return
	}

	uid, err := uuidv7.New()
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	sub := uid.String()

	tx, err := h.app.DB.BeginTxx(ctx, nil)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}

	err = h.app.Users.InsertActiveUser(ctx, tx, sub, normEmail, pwHash)
	if err != nil {
		_ = tx.Rollback()
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeVerificationFailed, i18n.MsgVerificationFailed)
			return
		}
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	if err := tx.Commit(); err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}

	secret := []byte(h.app.Config.JWT.Secret)
	jti, err := jwtaccess.NewJTI()
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	access, err := jwtaccess.SignAccessHS256(secret, sub, 1, h.app.Config.JWT.AccessTTLSec)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	refresh, err := jwtaccess.SignRefreshHS256(secret, sub, 1, jti, h.app.Config.JWT.RefreshTTLSec)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}

	rTTL := time.Duration(h.app.Config.JWT.RefreshTTLSec) * time.Second
	if err := h.app.Redis.Set(ctx, refreshCurKey(sub), jti, rTTL).Err(); err != nil {
		h.app.Logger.ErrorContext(ctx, "redis SET refresh:cur after verify", "error", err)
	}

	delPendingWithRetry(ctx, h.app, key)

	data := gin.H{
		"access_token":  access,
		"refresh_token": refresh,
		"token_type":    "Bearer",
		"expires_in":    h.app.Config.JWT.AccessTTLSec,
		"user":          gin.H{"uuid": sub, "email": normEmail},
	}
	httputil.JSONOK(c, data)
}

// Login handles POST /api/v1/auth/login (doc §11.9.16).
func (h *Handler) Login(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSONBody(c, h.app, &body) {
		return
	}

	normEmail := normalizeEmail(body.Email)
	if !validateEmailFormat(normEmail) {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidEmail, i18n.MsgInvalidEmail)
		return
	}
	if validatePasswordPolicy(body.Password) != nil {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidPassword, i18n.MsgInvalidPassword)
		return
	}

	ctx := c.Request.Context()
	cost := h.app.Config.BcryptCost
	row, err := h.app.Users.GetLoginByEmail(ctx, normEmail)
	if errors.Is(err, sql.ErrNoRows) {
		dh, derr := dummyBcryptHash(cost)
		if derr != nil {
			i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
			return
		}
		_ = bcrypt.CompareHashAndPassword(dh, []byte(body.Password))
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidCredentials, i18n.MsgInvalidCredentials)
		return
	}
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}

	if row.Status == model.UserStatusBanned {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusForbidden, i18n.CodeAccountDisabled, i18n.MsgAccountDisabled)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(body.Password)) != nil {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidCredentials, i18n.MsgInvalidCredentials)
		return
	}

	tv, err := h.app.Users.BumpTokenVersion(ctx, row.UUID)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}

	secret := []byte(h.app.Config.JWT.Secret)
	jti, err := jwtaccess.NewJTI()
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	access, err := jwtaccess.SignAccessHS256(secret, row.UUID, tv, h.app.Config.JWT.AccessTTLSec)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	refresh, err := jwtaccess.SignRefreshHS256(secret, row.UUID, tv, jti, h.app.Config.JWT.RefreshTTLSec)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	rTTL := time.Duration(h.app.Config.JWT.RefreshTTLSec) * time.Second
	if err := h.app.Redis.Set(ctx, refreshCurKey(row.UUID), jti, rTTL).Err(); err != nil {
		h.app.Logger.ErrorContext(ctx, "redis SET refresh:cur after login", "error", err)
	}

	writeTokenOK(c, row.UUID, normEmail, access, refresh, h.app.Config.JWT.AccessTTLSec)
}

// Refresh handles POST /api/v1/auth/refresh (doc §11.9.15).
func (h *Handler) Refresh(c *gin.Context) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !readJSONBody(c, h.app, &body) {
		return
	}
	raw := strings.TrimSpace(body.RefreshToken)
	if raw == "" {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}

	secret := []byte(h.app.Config.JWT.Secret)
	claims, err := jwtaccess.ParseRefreshHS256(secret, raw)
	if err != nil {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}

	ctx := c.Request.Context()
	row, err := h.app.Users.GetSessionByUUID(ctx, claims.Subject)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
			return
		}
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	if row.Status != model.UserStatusActive {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusForbidden, i18n.CodeAccountDisabled, i18n.MsgAccountDisabled)
		return
	}
	if row.TokenVersion != claims.TV {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeSessionRevoked, i18n.MsgSessionRevoked)
		return
	}

	cur, err := h.app.Redis.Get(ctx, refreshCurKey(claims.Subject)).Result()
	if err == redis.Nil || cur != claims.JTI {
		_ = h.app.Users.BumpTokenVersionExec(ctx, claims.Subject)
		_ = h.app.Redis.Del(ctx, refreshCurKey(claims.Subject)).Err()
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeSessionRevoked, i18n.MsgSessionRevoked)
		return
	}
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}

	newJTI, err := jwtaccess.NewJTI()
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	access, err := jwtaccess.SignAccessHS256(secret, claims.Subject, row.TokenVersion, h.app.Config.JWT.AccessTTLSec)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	refresh, err := jwtaccess.SignRefreshHS256(secret, claims.Subject, row.TokenVersion, newJTI, h.app.Config.JWT.RefreshTTLSec)
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	rTTL := time.Duration(h.app.Config.JWT.RefreshTTLSec) * time.Second
	if err := h.app.Redis.Set(ctx, refreshCurKey(claims.Subject), newJTI, rTTL).Err(); err != nil {
		h.app.Logger.ErrorContext(ctx, "redis SET refresh:cur after refresh", "error", err)
	}

	writeTokenOK(c, claims.Subject, row.Email, access, refresh, h.app.Config.JWT.AccessTTLSec)
}

// Logout handles POST /api/v1/auth/logout (doc §11.9.19).
func (h *Handler) Logout(c *gin.Context) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	if !readJSONBody(c, h.app, &body) {
		return
	}
	raw := strings.TrimSpace(body.RefreshToken)
	if raw == "" {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}

	secret := []byte(h.app.Config.JWT.Secret)
	claims, err := jwtaccess.ParseRefreshHS256(secret, raw)
	if err != nil {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}

	ctx := c.Request.Context()
	row, err := h.app.Users.GetSessionByUUID(ctx, claims.Subject)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
			return
		}
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	if row.Status != model.UserStatusActive {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusForbidden, i18n.CodeAccountDisabled, i18n.MsgAccountDisabled)
		return
	}

	cur, err := h.app.Redis.Get(ctx, refreshCurKey(claims.Subject)).Result()
	if err == redis.Nil || cur != claims.JTI {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeInvalidToken, i18n.MsgInvalidToken)
		return
	}
	if err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}

	if err := h.app.Users.BumpTokenVersionExec(ctx, claims.Subject); err != nil {
		i18n.JSONInternal(c, h.app.I18n, h.app.Config.I18n.DefaultLocale)
		return
	}
	_ = h.app.Redis.Del(ctx, refreshCurKey(claims.Subject)).Err()

	httputil.JSONOK(c, gin.H{"ok": true})
}

// Me handles GET /api/v1/me.
func (h *Handler) Me(c *gin.Context) {
	sub, ok := middleware.SubjectFromGin(c)
	if !ok {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeUnauthenticated, i18n.MsgUnauthenticated)
		return
	}

	httputil.JSONOK(c, gin.H{"sub": sub})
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

func delPendingWithRetry(ctx context.Context, app *appctx.AppContext, key string) {
	for i := 0; i < 3; i++ {
		if err := app.Redis.Del(ctx, key).Err(); err == nil {
			return
		}
		app.Logger.ErrorContext(ctx, "redis DEL pending failed", "key", key, "attempt", i+1)
		time.Sleep(10 * time.Millisecond)
	}
}

func sixDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func requireJSONContentType(c *gin.Context, app *appctx.AppContext) bool {
	ct := c.GetHeader("Content-Type")
	if ct == "" || !strings.Contains(strings.ToLower(ct), "application/json") {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidRequest, i18n.MsgInvalidRequest)
		return false
	}
	return true
}

func readJSONBody(c *gin.Context, app *appctx.AppContext, dst any) bool {
	if !requireJSONContentType(c, app) {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, int64(middleware.MaxJSONBodyBytes+1)))
	if err != nil || len(body) > middleware.MaxJSONBodyBytes {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidRequest, i18n.MsgInvalidRequest)
		return false
	}
	if err := json.Unmarshal(body, dst); err != nil {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidRequest, i18n.MsgInvalidRequest)
		return false
	}
	return true
}

func normalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func validateEmailFormat(norm string) bool {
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

func validatePasswordPolicy(password string) error {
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

func dummyBcryptHash(cost int) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(config.BcryptTimingDummyPasswordLogin), cost)
}

func otpMessage(normalizedEmail, otp string) string {
	return "v1:" + normalizedEmail + ":" + otp
}

func hashOTP(pepper, normalizedEmail, otp string) string {
	msg := otpMessage(normalizedEmail, otp)
	mac := hmac.New(sha256.New, []byte(pepper))
	_, _ = mac.Write([]byte(msg))
	return hex.EncodeToString(mac.Sum(nil))
}

func constantTimeOTPHash(storedHex, pepper, normalizedEmail, otp string) bool {
	got := hashOTP(pepper, normalizedEmail, otp)
	if len(got) != len(storedHex) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(storedHex)) == 1
}

func generateOTP6() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func pendingRegistrationKey(prefix, normalizedEmail string) string {
	h := sha256.Sum256([]byte(normalizedEmail))
	return prefix + fmt.Sprintf("%x", h)
}

func refreshCurKey(subUUID string) string {
	return "refresh:cur:" + subUUID
}
