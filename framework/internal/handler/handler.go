package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/httputil"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
	"github.com/brick/gin-ai-starter/framework/internal/middleware"
)

type Handler struct {
	app *appctx.AppContext
}

func New(app *appctx.AppContext) *Handler {
	return &Handler{app: app}
}

func (h *Handler) RegisterRoutes(r *gin.Engine) {
	r.GET("/health", h.Health)
	r.GET("/me", h.Me)
}

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"name":   h.app.Config.AppName,
	})
}

func (h *Handler) Me(c *gin.Context) {
	uid, ok := middleware.UIDFromGin(c)
	if !ok {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeMissingUID, i18n.MsgMissingUID)
		return
	}

	httputil.JSONOK(c, gin.H{"uid": uid})
}
