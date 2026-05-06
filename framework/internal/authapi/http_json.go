package authapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/brick/gin-ai-starter/framework/internal/appctx"
	"github.com/brick/gin-ai-starter/framework/internal/i18n"
)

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
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxPendingBody+1))
	if err != nil || len(body) > maxPendingBody {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidRequest, i18n.MsgInvalidRequest)
		return false
	}
	if err := json.Unmarshal(body, dst); err != nil {
		i18n.JSONError(c, app.I18n, app.Config.I18n.DefaultLocale, http.StatusBadRequest, i18n.CodeInvalidRequest, i18n.MsgInvalidRequest)
		return false
	}
	return true
}
