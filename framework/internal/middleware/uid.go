package middleware

import (
	"context"

	"github.com/gin-gonic/gin"
)

type ctxKey string

const uidCtxKey ctxKey = "uid"

func UIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := c.GetHeader("X-User-ID")
		if uid != "" {
			c.Set(string(uidCtxKey), uid)
			reqCtx := context.WithValue(c.Request.Context(), uidCtxKey, uid)
			c.Request = c.Request.WithContext(reqCtx)
		}
		c.Next()
	}
}

func UIDFromGin(c *gin.Context) (string, bool) {
	v, ok := c.Get(string(uidCtxKey))
	if !ok {
		return "", false
	}
	uid, ok := v.(string)
	if !ok || uid == "" {
		return "", false
	}
	return uid, true
}

func UIDFromContext(ctx context.Context) (string, bool) {
	v := ctx.Value(uidCtxKey)
	uid, ok := v.(string)
	if !ok || uid == "" {
		return "", false
	}
	return uid, true
}
