package authapi

import (
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	mailpkg "github.com/brick/gin-ai-starter/framework/internal/email"
	"github.com/brick/gin-ai-starter/framework/internal/httputil"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
)

const dummyPasswordForTiming = "Aa1!Z9#mK2$pL8@vN4&wQ6%xY7&tR5*uI3(oP0)hGfdaB"

// RegisterPost handles POST /api/v1/register (doc §11.1, §11.9.4, §11.9.10).
func RegisterPost(c *gin.Context, app *appctx.AppContext) {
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
	var exists bool
	if err := app.DB.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, normEmail); err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}

	cost := app.Config.BcryptCost
	writePending := !exists

	var hash []byte
	var err error
	if writePending {
		hash, err = bcrypt.GenerateFromPassword([]byte(body.Password), cost)
	} else {
		_, err = bcrypt.GenerateFromPassword([]byte(dummyPasswordForTiming), cost)
	}
	if err != nil {
		i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
		return
	}
	if writePending {
		otp, err := GenerateOTP6()
		if err != nil {
			i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
			return
		}
		otpHash := HashOTP(app.Config.Registration.OTPPepper, normEmail, otp)
		key := pendingRegistrationKey(app.Config.Registration.PendingRedisKeyPrefix, normEmail)
		ttl := time.Duration(app.Config.Registration.PendingVerificationTTLSec) * time.Second

		if err := app.Redis.HSet(ctx, key, map[string]any{
			"password_hash":          string(hash),
			"verification_code_hash": otpHash,
			"attempts":               "0",
		}).Err(); err != nil {
			i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
			return
		}
		if err := app.Redis.Expire(ctx, key, ttl).Err(); err != nil {
			i18n.JSONInternal(c, app.I18n, app.Config.I18n.DefaultLocale)
			return
		}

		_ = app.Mail.Send(ctx, mailpkg.Message{
			To:      normEmail,
			Subject: "Your verification code",
			Body:    "Your verification code is: " + otp + "\nIt expires in a few minutes.",
		})
	}

	httputil.JSONOK(c, gin.H{"next": "verify_email"})
}
