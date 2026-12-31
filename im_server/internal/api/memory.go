package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/agent"
)

const maxPage = 1_000_000

func (h handler) listMemories(c *gin.Context) {
	page, ok := number(c, "page", 1, 1, maxPage)
	if !ok {
		return
	}
	size, ok := number(c, "page_size", 20, 1, 100)
	if !ok {
		return
	}
	filter := agent.MemoryFilter{Query: c.Query("q"), Status: c.DefaultQuery("status", "active"),
		ConversationID: c.Query("conversation_id"), Page: page, PageSize: size}
	if !agent.ValidMemoryStatus(filter.Status) {
		abort(c, http.StatusUnprocessableEntity, "status 参数不正确")
		return
	}
	value, err := h.deps.Flows.ListMemories(c.Request.Context(), userID(c), filter)
	h.raw(c, value, err)
}

func (h handler) getMemory(c *gin.Context) {
	value, err := h.deps.Flows.GetMemory(c.Request.Context(), userID(c), c.Param("id"))
	h.raw(c, value, err)
}

func (h handler) deleteMemory(c *gin.Context) {
	value, err := h.deps.Memory.DeleteMemory(c.Request.Context(), userID(c), c.Param("id"))
	h.raw(c, value, err)
}

func (h handler) memorySource(c *gin.Context) {
	value, err := h.deps.Flows.GetMemorySource(c.Request.Context(), userID(c), c.Param("id"))
	h.raw(c, value, err)
}

func (h handler) memoryDocument(c *gin.Context) {
	value, err := h.deps.Memory.GetMemoryDocument(c.Request.Context(), userID(c))
	h.raw(c, value, err)
}

func (h handler) memoryConversations(c *gin.Context) {
	values, err := h.deps.Flows.ListMemoryConversations(c.Request.Context(), userID(c))
	respondItems(h, c, values, err)
}

func (h handler) testRecall(c *gin.Context) {
	var req struct {
		Query    string         `json:"query" binding:"required,max=20000"`
		Settings map[string]any `json:"config"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.TestRecall(c.Request.Context(), userID(c), req.Query, req.Settings)
	h.raw(c, value, err)
}

func (h handler) retrievalSettings(c *gin.Context) {
	value, err := h.deps.Memory.GetRetrievalSettings(c.Request.Context(), userID(c))
	h.raw(c, value, err)
}

func (h handler) saveRetrievalSettings(c *gin.Context) {
	req := map[string]any{}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Memory.UpdateRetrievalSettings(c.Request.Context(), userID(c), req)
	h.raw(c, value, err)
}

func (h handler) processingSettings(c *gin.Context) {
	value, err := h.deps.Memory.GetProcessingSettings(c.Request.Context(), userID(c))
	h.raw(c, value, err)
}

func (h handler) saveProcessingSettings(c *gin.Context) {
	req := map[string]any{}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Memory.UpdateProcessingSettings(c.Request.Context(), userID(c), req)
	h.raw(c, value, err)
}

func (h handler) listBatches(c *gin.Context) {
	page, ok := number(c, "page", 1, 1, maxPage)
	if !ok {
		return
	}
	size, ok := number(c, "page_size", 20, 1, 100)
	if !ok {
		return
	}
	value, err := h.deps.Memory.ListMemoryBatches(c.Request.Context(), userID(c), page, size)
	h.raw(c, value, err)
}

func (h handler) getBatch(c *gin.Context) {
	value, err := h.deps.Memory.GetMemoryBatch(c.Request.Context(), userID(c), c.Param("id"))
	h.raw(c, value, err)
}

func (h handler) retryBatch(c *gin.Context) {
	value, err := h.deps.Memory.RetryMemoryBatch(c.Request.Context(), userID(c), c.Param("id"))
	h.raw(c, value, err)
}

func (h handler) deleteBatch(c *gin.Context) {
	value, err := h.deps.Memory.DeleteMemoryBatch(c.Request.Context(), userID(c), c.Param("id"))
	h.raw(c, value, err)
}
