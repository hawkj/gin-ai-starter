package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/authapi"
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
	v1 := r.Group("/api/v1")
	v1.Use(middleware.RateLimit(h.app))
	v1.Use(middleware.BearerAuth(h.app))
	v1.POST("/register", h.Register)
	v1.POST("/register/verify", h.Verify)
	v1.POST("/auth/login", h.Login)
	v1.POST("/auth/refresh", h.Refresh)
	v1.POST("/auth/logout", h.Logout)
	v1.GET("/me", h.Me)
}

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
		"name":   h.app.Config.AppName,
	})
}

func (h *Handler) Register(c *gin.Context) {
	authapi.RegisterPost(c, h.app)
}

func (h *Handler) Verify(c *gin.Context) {
	authapi.VerifyPost(c, h.app)
}

func (h *Handler) Login(c *gin.Context) {
	authapi.LoginPost(c, h.app)
}

func (h *Handler) Refresh(c *gin.Context) {
	authapi.RefreshPost(c, h.app)
}

func (h *Handler) Logout(c *gin.Context) {
	authapi.LogoutPost(c, h.app)
}

func (h *Handler) Me(c *gin.Context) {
	sub, ok := middleware.SubjectFromGin(c)
	if !ok {
		i18n.JSONError(c, h.app.I18n, h.app.Config.I18n.DefaultLocale, http.StatusUnauthorized, i18n.CodeUnauthenticated, i18n.MsgUnauthenticated)
		return
	}

	httputil.JSONOK(c, gin.H{"sub": sub})
}
