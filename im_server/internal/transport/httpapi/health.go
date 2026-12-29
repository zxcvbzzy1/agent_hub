package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const healthTimeout = 2 * time.Second

type healthHandler struct {
	checks map[string]Pinger
	logger *slog.Logger
}

// get 逐个检查外部依赖，任何一个不可用就返回 503。
func (h healthHandler) get(c *gin.Context) {
	status := http.StatusOK
	body := gin.H{"service": "im_server", "status": "ok"}
	for name, check := range h.checks {
		ctx, cancel := context.WithTimeout(c.Request.Context(), healthTimeout)
		err := check.Ping(ctx)
		cancel()
		body[name] = "ok"
		if err != nil {
			h.logger.WarnContext(c.Request.Context(), "health check failed", "dependency", name, "error", err)
			body[name], body["status"] = "unavailable", "unavailable"
			status = http.StatusServiceUnavailable
		}
	}
	c.JSON(status, body)
}
