package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
)

// taskRequest 可以直接带上消息内容，也可以用 message_id 指定已经发送的消息。
type taskRequest struct {
	messageRequest
	MessageID string   `json:"message_id"`
	Mode      run.Mode `json:"mode"`
}

func (h handler) startTask(c *gin.Context) {
	var req taskRequest
	if !bindJSON(c, &req) {
		return
	}
	ctx, conversationID := c.Request.Context(), c.Param("id")
	response := gin.H{}
	if req.Mode != "" && !req.Mode.Valid() {
		abort(c, http.StatusBadRequest, "mode 必须是 react 或 plan")
		return
	}
	if req.MessageID == "" {
		saved, err := h.deps.Messages.Post(ctx, userID(c), req.draft(conversationID))
		if err != nil {
			h.errs.write(c, err)
			return
		}
		req.MessageID, response["message"] = saved.ID, saved
	}
	task, err := h.deps.Tasks.Start(ctx, userID(c), conversationID, req.MessageID, req.Mode)
	if err != nil {
		h.errs.write(c, err)
		return
	}
	if saved, ok := response["message"].(message.Message); ok {
		saved.RunID, saved.Status = task.ID, string(task.Status)
		response["message"] = saved
	}
	response["item"] = task
	c.JSON(http.StatusOK, response)
}

func (h handler) regenerate(c *gin.Context) {
	var req struct {
		Mode run.Mode `json:"mode"`
	}
	if !bindJSON(c, &req) {
		return
	}
	task, err := h.deps.Tasks.Regenerate(c.Request.Context(), userID(c), c.Param("id"), c.Param("message_id"), req.Mode)
	h.item(c, task, err)
}

func (h handler) listTasks(c *gin.Context) {
	values, err := h.deps.Tasks.List(c.Request.Context(), userID(c), c.Param("id"))
	respondItems(h, c, values, err)
}

func (h handler) activeTasks(c *gin.Context) {
	active, recent, err := h.deps.Tasks.ListActive(c.Request.Context(), userID(c))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": orEmpty(active), "recent": orEmpty(recent)})
}

func (h handler) getTask(c *gin.Context) {
	task, err := h.deps.Tasks.Get(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, task, err)
}

func (h handler) cancelTask(c *gin.Context) {
	task, err := h.deps.Runs.Cancel(c.Request.Context(), userID(c), c.Param("id"))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"item": task})
}

// runEvents 按 Accept 返回完整列表或实时事件流。agent_id 只看一个智能体。
func (h handler) runEvents(c *gin.Context) {
	ctx, id, agentID := c.Request.Context(), c.Param("id"), c.Query("agent_id")
	if !wantsStream(c) {
		events, err := h.deps.Runs.Events(ctx, userID(c), id, agentID)
		respondItems(h, c, events, err)
		return
	}
	frames, err := h.deps.Runs.Watch(ctx, userID(c), id, agentID, c.GetHeader("Last-Event-ID"))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	h.stream(c, runFrames(frames))
}

func (h handler) contextUsage(c *gin.Context) {
	values, err := h.deps.Runs.ContextUsage(c.Request.Context(), userID(c), c.Param("id"))
	respondItems(h, c, values, err)
}

func (h handler) listConfirmations(c *gin.Context) {
	values, err := h.deps.Runs.Confirmations(c.Request.Context(), userID(c), c.Param("id"))
	respondItems(h, c, values, err)
}

func (h handler) resolveConfirmation(c *gin.Context) {
	var req struct {
		Approved *bool  `json:"approved" binding:"required"`
		Reason   string `json:"reason"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Runs.Resolve(c.Request.Context(), userID(c), c.Param("id"), c.Param("confirmation_id"), *req.Approved, req.Reason)
	h.item(c, value, err)
}

func (h handler) answerQuestion(c *gin.Context) {
	var req struct {
		Answers []run.Answer `json:"answers" binding:"required,min=1,max=3"`
		FileIDs []string     `json:"file_ids" binding:"max=10"`
	}
	if !bindJSON(c, &req) {
		return
	}
	question, saved, err := h.deps.Questions.Answer(c.Request.Context(), userID(c), c.Param("id"), c.Param("confirmation_id"),
		req.Answers, req.FileIDs)
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"item": question, "message": saved})
}
