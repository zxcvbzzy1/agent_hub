package api

import (
	"time"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/task"
)

// trainingRequest 的 scope 选择要导出的任务：指定任务、整个会话，或者开始时间在一段时间内的任务。
type trainingRequest struct {
	Format string `json:"format" binding:"required"`
	Scope  struct {
		RunIDs         []string  `json:"run_ids" binding:"max=500"`
		ConversationID string    `json:"conversation_id"`
		Since          time.Time `json:"since"`
		Until          time.Time `json:"until"`
	} `json:"scope"`
	IncludeFailed    bool `json:"include_failed"`
	IncludeReasoning bool `json:"include_reasoning"`
}

func (r trainingRequest) query() task.TrainingQuery {
	return task.TrainingQuery{Format: r.Format, RunIDs: r.Scope.RunIDs, Since: r.Scope.Since, Until: r.Scope.Until,
		IncludeFailed: r.IncludeFailed, IncludeReasoning: r.IncludeReasoning}
}

func (h handler) previewTrainingExport(c *gin.Context) {
	var req trainingRequest
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.PreviewTrainingExport(c.Request.Context(), userID(c), req.Scope.ConversationID, req.query())
	h.item(c, value, err)
}

func (h handler) exportTrainingData(c *gin.Context) {
	var req trainingRequest
	if !bindJSON(c, &req) {
		return
	}
	content, err := h.deps.Flows.ExportTrainingData(c.Request.Context(), userID(c), req.Scope.ConversationID, req.query())
	if err != nil {
		h.errs.write(c, err)
		return
	}
	download(c, req.Format+".zip", "application/zip", content)
}

func (h handler) rateMessage(c *gin.Context) {
	var req struct {
		Rating *string `json:"rating" binding:"required"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.RateMessage(c.Request.Context(), userID(c), c.Param("id"), *req.Rating)
	h.item(c, value, err)
}
