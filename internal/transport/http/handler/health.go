package handler

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/myopaingthu/hospital-middleware/internal/transport/http/response"
)

// HealthStatus is the payload of the probes.
type HealthStatus struct {
	Status string `json:"status" example:"ok"`
}

// Health serves the liveness and readiness probes used by Docker and nginx.
type Health struct {
	ping func(ctx context.Context) error
}

// NewHealth takes the readiness check to run, typically a database ping.
func NewHealth(ping func(ctx context.Context) error) *Health {
	return &Health{ping: ping}
}

// Live godoc
// @Summary      Liveness probe
// @Description  Reports that the process is running. It never touches a dependency.
// @Tags         health
// @Produce      json
// @Success      200  {object}  handler.HealthStatus
// @Router       /healthz [get]
func (h *Health) Live(c *gin.Context) {
	c.JSON(http.StatusOK, HealthStatus{Status: "ok"})
}

// Ready godoc
// @Summary      Readiness probe
// @Description  Reports whether the service can serve traffic, including its database.
// @Tags         health
// @Produce      json
// @Success      200  {object}  handler.HealthStatus
// @Failure      503  {object}  response.ErrorEnvelope  "A dependency is unavailable"
// @Router       /readyz [get]
func (h *Health) Ready(c *gin.Context) {
	if err := h.ping(c.Request.Context()); err != nil {
		response.FailWith(
			c,
			http.StatusServiceUnavailable,
			response.CodeUpstreamFailure,
			"database is unavailable",
			nil,
		)

		return
	}

	c.JSON(http.StatusOK, HealthStatus{Status: "ok"})
}
