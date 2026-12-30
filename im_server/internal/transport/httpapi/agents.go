package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/legacy/domain/agent"
)

func (h handler) listAgents(c *gin.Context) {
	values, err := h.deps.Agents.ListAgents(c.Request.Context(), userID(c))
	respondItems(h, c, values, err)
}

func (h handler) getAgent(c *gin.Context) {
	value, err := h.deps.Agents.GetAgent(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, value, err)
}

func (h handler) createAgent(c *gin.Context) {
	var req struct {
		Name       string         `json:"name" binding:"required"`
		Type       string         `json:"agent_type"`
		RolePrompt string         `json:"role_prompt"`
		Metadata   map[string]any `json:"metadata"`
		ToolNames  []string       `json:"tool_names"`
		ToolFields []string       `json:"tool_fields"`
	}
	if !bindJSON(c, &req) {
		return
	}
	if req.Type == "" {
		req.Type = agent.TypeExecutor
	}
	draft := agent.Draft{Name: req.Name, Type: req.Type, RolePrompt: req.RolePrompt, Metadata: req.Metadata,
		Tools: &agent.ToolSelection{Names: req.ToolNames, Fields: req.ToolFields}}
	value, err := h.deps.Agents.CreateAgent(c.Request.Context(), userID(c), draft)
	h.item(c, value, err)
}

func (h handler) updateAgent(c *gin.Context) {
	var req struct {
		Name       *string        `json:"name"`
		RolePrompt *string        `json:"role_prompt"`
		Metadata   map[string]any `json:"metadata"`
		ToolNames  *[]string      `json:"tool_names"`
		ToolFields *[]string      `json:"tool_fields"`
	}
	if !bindJSON(c, &req) {
		return
	}
	changes := agent.Changes{Name: req.Name, RolePrompt: req.RolePrompt, Metadata: req.Metadata}
	if req.ToolNames != nil || req.ToolFields != nil {
		// 两个字段一起表示工具范围，只提交一个会丢掉另一个。
		if req.ToolNames == nil || req.ToolFields == nil {
			abort(c, http.StatusBadRequest, "tool_names 和 tool_fields 必须一起提交")
			return
		}
		changes.Tools = &agent.ToolSelection{Names: *req.ToolNames, Fields: *req.ToolFields}
	}
	value, err := h.deps.Agents.UpdateAgent(c.Request.Context(), userID(c), c.Param("id"), changes)
	h.item(c, value, err)
}

func (h handler) deleteAgent(c *gin.Context) {
	id := c.Param("id")
	err := h.deps.AgentRemover.Delete(c.Request.Context(), userID(c), id)
	h.item(c, gin.H{"agent_id": id, "deleted": true}, err)
}

func (h handler) listContexts(c *gin.Context) {
	values, err := h.deps.Agents.ListContexts(c.Request.Context(), userID(c))
	respondItems(h, c, values, err)
}

func (h handler) buildAgent(c *gin.Context) {
	var req struct {
		Messages []agent.BuilderTurn `json:"messages" binding:"required,min=1"`
		Draft    map[string]any      `json:"draft"`
	}
	if !bindJSON(c, &req) {
		return
	}
	reply, err := h.deps.Agents.BuildAgent(c.Request.Context(), req.Messages, req.Draft)
	h.item(c, reply, err)
}

func (h handler) listTools(c *gin.Context) {
	values, err := h.deps.Tools.ListTools(c.Request.Context())
	respondItems(h, c, values, err)
}

func (h handler) getToolConfig(c *gin.Context) {
	value, err := h.deps.Tools.GetToolConfig(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, value, err)
}

func (h handler) updateToolConfig(c *gin.Context) {
	req := map[string]any{}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Tools.UpdateToolConfig(c.Request.Context(), userID(c), c.Param("id"), req)
	h.item(c, value, err)
}
