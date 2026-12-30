package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/legacy/domain/skill"
)

type skillRequest struct {
	ID          string   `json:"id"`
	Name        string   `json:"name" binding:"required"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Content     string   `json:"content" binding:"required"`
}

func (r skillRequest) skill(id string) skill.Skill {
	return skill.Skill{ID: id, Name: r.Name, Description: r.Description, Tags: r.Tags, Content: r.Content}
}

func (h handler) listSkills(c *gin.Context) {
	values, err := h.deps.Skills.ListSkills(c.Request.Context())
	respondItems(h, c, values, err)
}

func (h handler) getSkill(c *gin.Context) {
	value, err := h.deps.Skills.GetSkill(c.Request.Context(), c.Param("id"))
	h.item(c, value, err)
}

func (h handler) createSkill(c *gin.Context) {
	var req skillRequest
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Skills.CreateSkill(c.Request.Context(), userID(c), req.skill(req.ID))
	h.item(c, value, err)
}

func (h handler) updateSkill(c *gin.Context) {
	var req skillRequest
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Skills.UpdateSkill(c.Request.Context(), userID(c), req.skill(c.Param("id")))
	h.item(c, value, err)
}

func (h handler) copySkill(c *gin.Context) {
	value, err := h.deps.Skills.CopySkill(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, value, err)
}

func (h handler) deleteSkill(c *gin.Context) {
	id := c.Param("id")
	err := h.deps.Skills.DeleteSkill(c.Request.Context(), userID(c), id)
	h.item(c, gin.H{"id": id, "deleted": true}, err)
}

func (h handler) listDeployments(c *gin.Context) {
	values, err := h.deps.Deployments.ListDeployments(c.Request.Context(), userID(c))
	respondItems(h, c, values, err)
}

func (h handler) stopDeployment(c *gin.Context) {
	value, err := h.deps.Deployments.StopDeployment(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, value, err)
}

func (h handler) restartDeployment(c *gin.Context) {
	value, err := h.deps.Deployments.RestartDeployment(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, value, err)
}

func (h handler) touchDeployment(c *gin.Context) {
	if err := h.deps.Deployments.KeepAliveDeployment(c.Request.Context(), userID(c), c.Param("id")); err != nil {
		h.errs.write(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h handler) downloadDeployment(c *gin.Context) {
	id := c.Param("id")
	content, err := h.deps.Deployments.DownloadDeployment(c.Request.Context(), userID(c), id)
	if err != nil {
		h.errs.write(c, err)
		return
	}
	download(c, id+".zip", "application/zip", content)
}
