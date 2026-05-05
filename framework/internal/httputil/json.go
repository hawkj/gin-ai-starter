package httputil

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// JSONOK writes {"data": ...} with HTTP 200. Use the same envelope style as API success paths.
func JSONOK(c *gin.Context, data gin.H) {
	JSONData(c, http.StatusOK, data)
}

// JSONData writes {"data": ...} with the given status. Pass nil or empty gin.H{} for an empty object.
func JSONData(c *gin.Context, status int, data gin.H) {
	if data == nil {
		data = gin.H{}
	}
	c.JSON(status, gin.H{"data": data})
}
