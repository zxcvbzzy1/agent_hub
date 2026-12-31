package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/task"
)

func (h handler) listPermissions(c *gin.Context) {
	value, err := h.deps.Flows.ListPermissions(c.Request.Context(), userID(c), c.Param("id"))
	h.permissions(c, value, err)
}

func (h handler) updatePermissions(c *gin.Context) {
	var req task.PermissionChanges
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.UpdatePermissions(c.Request.Context(), userID(c), c.Param("id"), req)
	h.permissions(c, value, err)
}

func (h handler) permissions(c *gin.Context, value task.Permissions, err error) {
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, value)
}

func (h handler) revokePermission(c *gin.Context) {
	id := c.Param("permission_id")
	err := h.deps.Flows.RevokePermission(c.Request.Context(), userID(c), c.Param("id"), id)
	h.item(c, gin.H{"id": id, "deleted": true}, err)
}
