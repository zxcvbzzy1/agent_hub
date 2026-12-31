package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/task"
	"agenthub/internal/flow"
	"agenthub/internal/shared/fault"
)

// taskRequest 可以直接带上消息内容，也可以用 message_id 指定已经发送的消息。
type taskRequest struct {
	messageRequest
	MessageID string `json:"message_id"`
	Mode      string `json:"mode"`
}

func (h handler) startTask(c *gin.Context) {
	var req taskRequest
	if !bindJSON(c, &req) {
		return
	}
	id := c.Param("id")
	started, err := h.deps.Flows.StartTask(c.Request.Context(), userID(c),
		flow.Start{ConversationID: id, MessageID: req.MessageID, Mode: req.Mode, Draft: req.draft(id)})
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"item": started.Run, "message": started.Message, "queued": started.Queued})
}

func (h handler) withdrawMessage(c *gin.Context) {
	value, err := h.deps.Flows.WithdrawMessage(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, value, err)
}

func (h handler) regenerate(c *gin.Context) {
	var req struct {
		Mode string `json:"mode"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.Regenerate(c.Request.Context(), userID(c), c.Param("id"), c.Param("message_id"), req.Mode)
	h.item(c, value, err)
}

func (h handler) listTasks(c *gin.Context) {
	values, err := h.deps.Flows.ListTasks(c.Request.Context(), userID(c), c.Param("id"))
	respondViews(h, c, values, err)
}

func (h handler) activeTasks(c *gin.Context) {
	running, recent, err := h.deps.Tasks.ListActive(c.Request.Context(), userID(c))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": views(running), "recent": views(recent)})
}

func (h handler) getTask(c *gin.Context) {
	run, err := h.deps.Tasks.Get(c.Request.Context(), userID(c), c.Param("id"))
	respondView(h, c, run, err)
}

func (h handler) cancelTask(c *gin.Context) {
	run, err := h.deps.Tasks.Cancel(c.Request.Context(), userID(c), c.Param("id"))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"item": run.View()})
}

// runEvents 按 Accept 返回完整列表或实时事件流。agent_id 只看一个智能体。
func (h handler) runEvents(c *gin.Context) {
	ctx, id, agentID := c.Request.Context(), c.Param("id"), c.Query("agent_id")
	if !wantsStream(c) {
		events, err := h.deps.Tasks.Events(ctx, userID(c), id, agentID)
		respondItems(h, c, events, err)
		return
	}
	frames, err := h.deps.Tasks.Watch(ctx, userID(c), id, agentID, c.GetHeader("Last-Event-ID"))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	h.stream(c, runFrames(frames))
}

func (h handler) contextUsage(c *gin.Context) {
	values, err := h.deps.Tasks.ContextUsage(c.Request.Context(), userID(c), c.Param("id"))
	respondItems(h, c, values, err)
}

func (h handler) contextSnapshot(c *gin.Context) {
	value, err := h.deps.Tasks.ContextSnapshot(c.Request.Context(), userID(c), c.Param("id"), c.Query("agent_id"))
	h.item(c, value, err)
}

func (h handler) listConfirmations(c *gin.Context) {
	values, err := h.deps.Tasks.Confirmations(c.Request.Context(), userID(c), c.Param("id"))
	respondItems(h, c, values, err)
}

func (h handler) resolveConfirmation(c *gin.Context) {
	var req struct {
		Approved *bool  `json:"approved" binding:"required"`
		Reason   string `json:"reason" binding:"max=500"`
		Remember bool   `json:"remember"`
	}
	if !bindJSON(c, &req) {
		return
	}
	if req.Remember {
		if !*req.Approved {
			h.errs.write(c, fault.Invalid("只有允许的操作可以在会话里记住"))
			return
		}
		value, err := h.deps.Tasks.Remember(c.Request.Context(), userID(c), c.Param("id"), c.Param("confirmation_id"))
		h.item(c, value, err)
		return
	}
	value, err := h.deps.Tasks.Resolve(c.Request.Context(), userID(c), c.Param("id"), c.Param("confirmation_id"), *req.Approved, req.Reason)
	h.item(c, value, err)
}

func (h handler) answerQuestion(c *gin.Context) {
	var req struct {
		Answers []task.Answer `json:"answers" binding:"required,min=1,max=3"`
		FileIDs []string      `json:"file_ids" binding:"max=10"`
	}
	if !bindJSON(c, &req) {
		return
	}
	answered, err := h.deps.Flows.AnswerQuestion(c.Request.Context(), userID(c), c.Param("id"), c.Param("confirmation_id"),
		req.Answers, req.FileIDs)
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"item": answered.Item, "message": answered.Message})
}

// confirmCreation 提交用户修改并确认的创建方案。
func (h handler) confirmCreation(c *gin.Context) {
	var plan task.Plan
	if !bindJSON(c, &plan) {
		return
	}
	value, err := h.deps.Flows.ConfirmCreation(c.Request.Context(), userID(c), c.Param("id"), c.Param("confirmation_id"), plan)
	h.item(c, value, err)
}
