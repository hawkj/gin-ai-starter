package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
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
