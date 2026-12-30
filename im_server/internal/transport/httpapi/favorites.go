package httpapi

import (
	"github.com/gin-gonic/gin"

	"agenthub/internal/legacy/domain/favorite"
)

func (h handler) listFavorites(c *gin.Context) {
	values, err := h.deps.Favorites.List(c.Request.Context(), userID(c), c.Query("conversation_id"))
	respondItems(h, c, values, err)
}

func (h handler) createFavorite(c *gin.Context) {
	var req struct {
		ConversationID string `json:"conversation_id" binding:"required"`
		Title          string `json:"title"`
		Content        string `json:"content"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Favorites.Create(c.Request.Context(), userID(c), req.ConversationID, req.Title, req.Content)
	h.item(c, value, err)
}

func (h handler) favoriteMessage(c *gin.Context) {
	var req struct {
		Title string `json:"title"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Favorites.CreateFromMessage(c.Request.Context(), userID(c), c.Param("id"), req.Title)
	h.item(c, value, err)
}

func (h handler) updateFavorite(c *gin.Context) {
	var req struct {
		Title   *string `json:"title"`
		Content *string `json:"content"`
		Enabled *bool   `json:"enabled"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Favorites.Update(c.Request.Context(), userID(c), c.Param("id"), favorite.Changes(req))
	h.item(c, value, err)
}

func (h handler) deleteFavorite(c *gin.Context) {
	id := c.Param("id")
	err := h.deps.Favorites.Delete(c.Request.Context(), userID(c), id)
	h.item(c, gin.H{"favorite_id": id, "deleted": true}, err)
}
