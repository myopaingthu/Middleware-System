package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
)

// Recovery turns a panic into a 500 instead of a dropped connection, and records the
// stack server-side only.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		logger.ErrorContext(
			c.Request.Context(),
			"recovered from panic",
			"request_id", RequestIDFrom(c),
			"route", c.FullPath(),
			"panic", recovered,
			"stack", string(debug.Stack()),
		)

		response.FailWith(c, http.StatusInternalServerError, response.CodeInternal, "internal server error", nil)
	})
}
