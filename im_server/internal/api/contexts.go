package api

import (
	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/agent"
)

type contextLayoutRequest struct {
	Items []struct {
		ProviderID string `json:"provider_id" binding:"required"`
		Enabled    *bool  `json:"enabled" binding:"required"`
	} `json:"items" binding:"required,dive"`
}

func (h handler) getContextLayout(c *gin.Context) {
	value, err := h.deps.Contexts.Layout(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, value, err)
}

func (h handler) saveContextLayout(c *gin.Context) {
	var req contextLayoutRequest
	if !bindJSON(c, &req) {
		return
	}
	choices := make([]agent.ContextChoice, 0, len(req.Items))
	for _, item := range req.Items {
		choices = append(choices, agent.ContextChoice{ProviderID: item.ProviderID, Enabled: *item.Enabled})
	}
	value, err := h.deps.Contexts.SaveLayout(c.Request.Context(), userID(c), c.Param("id"), choices)
	h.item(c, value, err)
}

func (h handler) resetContextLayout(c *gin.Context) {
	value, err := h.deps.Contexts.ResetLayout(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, value, err)
}
