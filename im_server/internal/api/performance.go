package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/agent"
)

// maxUTCOffset 是时区与 UTC 相差的最大分钟数。
const maxUTCOffset = 14 * 60

func (h handler) modelPerformance(c *gin.Context) {
	period := c.DefaultQuery("range", agent.DefaultPerformanceRange)
	if !agent.ValidPerformanceRange(period) {
		abort(c, http.StatusUnprocessableEntity, "range 参数不正确")
		return
	}
	offset, ok := number(c, "utc_offset", 0, -maxUTCOffset, maxUTCOffset)
	if !ok {
		return
	}
	value, err := h.deps.Performance.GetModelPerformance(c.Request.Context(), userID(c), period, offset)
	h.item(c, value, err)
}
