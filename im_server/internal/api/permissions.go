package api

import "github.com/gin-gonic/gin"

func (h handler) listPermissions(c *gin.Context) {
	values, err := h.deps.Flows.ListPermissions(c.Request.Context(), userID(c), c.Param("id"))
	respondItems(h, c, values, err)
}

func (h handler) revokePermission(c *gin.Context) {
	id := c.Param("permission_id")
	err := h.deps.Flows.RevokePermission(c.Request.Context(), userID(c), c.Param("id"), id)
	h.item(c, gin.H{"id": id, "deleted": true}, err)
}
