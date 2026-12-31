package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/chat"
)

type conversationRequest struct {
	Title          string               `json:"title"`
	LeadAgentID    string               `json:"lead_agent_id"`
	MemberAgentIDs []string             `json:"member_agent_ids"`
	Mode           string               `json:"mode"`
	WorkspacePath  string               `json:"workspace_path"`
	MemoryWrite    *bool                `json:"memory_write_enabled"`
	Knowledge      *chat.KnowledgeScope `json:"knowledge"`
	AvatarURL      string               `json:"avatar_url"`
	CopyFrom       string               `json:"copy_from"`
}

type conversationChanges struct {
	Title          *string              `json:"title"`
	LeadAgentID    *string              `json:"lead_agent_id"`
	MemberAgentIDs *[]string            `json:"member_agent_ids"`
	Mode           *string              `json:"mode"`
	WorkspacePath  *string              `json:"workspace_path"`
	MemoryWrite    *bool                `json:"memory_write_enabled"`
	Knowledge      *chat.KnowledgeScope `json:"knowledge"`
	AvatarURL      *string              `json:"avatar_url"`
	Pinned         *bool                `json:"pinned"`
	Archived       *bool                `json:"archived"`
}

func (h handler) createConversation(c *gin.Context) {
	var req conversationRequest
	if !bindJSON(c, &req) {
		return
	}
	created, err := h.deps.Flows.CreateConversation(c.Request.Context(), userID(c), chat.ConversationDraft{
		Title: req.Title, LeadAgentID: req.LeadAgentID, MemberAgentIDs: req.MemberAgentIDs, Mode: req.Mode,
		WorkspacePath: req.WorkspacePath, MemoryWrite: req.MemoryWrite, Knowledge: req.Knowledge, AvatarURL: req.AvatarURL,
		CopyFrom: req.CopyFrom,
	})
	h.item(c, created, err)
}

func (h handler) listConversations(c *gin.Context) {
	values, err := h.deps.Conversations.List(c.Request.Context(), userID(c))
	respondItems(h, c, values, err)
}

func (h handler) getConversation(c *gin.Context) {
	value, err := h.deps.Conversations.Get(c.Request.Context(), userID(c), c.Param("id"))
	respondView(h, c, value, err)
}

func (h handler) updateConversation(c *gin.Context) {
	var req conversationChanges
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.UpdateConversation(c.Request.Context(), userID(c), c.Param("id"), chat.ConversationChanges(req))
	h.item(c, value, err)
}

func (h handler) deleteConversation(c *gin.Context) {
	id := c.Param("id")
	err := h.deps.Flows.DeleteConversation(c.Request.Context(), userID(c), id)
	h.item(c, gin.H{"conversation_id": id, "deleted": true}, err)
}

func (h handler) activity(c *gin.Context) {
	values, err := h.deps.Conversations.Activity(c.Request.Context(), userID(c))
	respondItems(h, c, values, err)
}

func (h handler) conversationEvents(c *gin.Context) {
	frames, err := h.deps.Flows.Subscribe(c.Request.Context(), userID(c), c.Param("id"), c.GetHeader("Last-Event-ID"))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	h.stream(c, conversationFrames(frames))
}

type messageRequest struct {
	Parts    []partRequest `json:"content_parts"`
	Mentions []string      `json:"mentions"`
	ReplyTo  string        `json:"reply_to"`
	QuoteOf  string        `json:"quote_of"`
	ClientID string        `json:"client_message_id"`
}

// partRequest 只包含用户可以提交的字段，附件的名称和大小由服务端填写。
type partRequest struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	Language string `json:"language"`
	Diff     string `json:"diff"`
	Title    string `json:"title"`
	FileID   string `json:"file_id"`
}

func (r messageRequest) draft(conversationID string) chat.MessageDraft {
	parts := make([]chat.Part, 0, len(r.Parts))
	for _, part := range r.Parts {
		if part.Type == "" {
			part.Type = chat.PartText
		}
		parts = append(parts, chat.Part{Type: part.Type, Text: part.Text, Language: part.Language, Diff: part.Diff,
			Title: part.Title, FileID: part.FileID})
	}
	return chat.MessageDraft{ConversationID: conversationID, Parts: parts, Mentions: orEmpty(r.Mentions), ReplyTo: r.ReplyTo,
		QuoteOf: r.QuoteOf, ClientID: r.ClientID}
}

func (h handler) postMessage(c *gin.Context) {
	var req messageRequest
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.PostMessage(c.Request.Context(), userID(c), req.draft(c.Param("id")))
	h.item(c, value, err)
}

func (h handler) listMessages(c *gin.Context) {
	limit, ok := number(c, "limit", 0, 1, 200)
	if !ok {
		return
	}
	page, err := h.deps.Flows.ListMessages(c.Request.Context(), userID(c), c.Param("id"), c.Query("before_id"), limit)
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": orEmpty(page.Items), "has_more": page.HasMore})
}

func (h handler) recordAction(c *gin.Context) {
	var req struct {
		Type    string         `json:"action_type" binding:"required"`
		Payload map[string]any `json:"payload"`
	}
	if !bindJSON(c, &req) {
		return
	}
	if req.Payload == nil {
		req.Payload = map[string]any{}
	}
	value, err := h.deps.Flows.RecordAction(c.Request.Context(), userID(c), c.Param("id"), req.Type, req.Payload)
	h.item(c, value, err)
}
