package middleware

import (
	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/i18n"
)

// LocaleMiddleware resolves the request locale from ?lang= and Accept-Language, defaulting to defaultLocale.
func LocaleMiddleware(defaultLocale string) gin.HandlerFunc {
	def := i18n.NormalizeLocale(defaultLocale)
	return func(c *gin.Context) {
		lang := i18n.ResolveLocale(c.GetHeader("Accept-Language"), c.Query("lang"), def)
		c.Set(i18n.ContextLocaleKey, lang)
		c.Next()
	}
}
