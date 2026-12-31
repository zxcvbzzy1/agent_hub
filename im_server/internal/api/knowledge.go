package api

import (
	"math"
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/agent"
)

const maxKnowledgePage = 100

func knowledgeRef(c *gin.Context) agent.KnowledgeRef {
	return agent.KnowledgeRef{OwnerID: userID(c), BaseID: c.Param("id"), DocumentID: c.Param("doc_id")}
}

func (h handler) listKnowledgeBases(c *gin.Context) {
	values, err := h.deps.Knowledge.List(c.Request.Context(), userID(c))
	respondItems(h, c, values, err)
}

func (h handler) createKnowledgeBase(c *gin.Context) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Knowledge.Create(c.Request.Context(), userID(c), req.Name, req.Description)
	h.item(c, value, err)
}

func (h handler) updateKnowledgeBase(c *gin.Context) {
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Knowledge.Update(c.Request.Context(), userID(c), c.Param("id"), agent.KnowledgeChanges(req))
	h.item(c, value, err)
}

func (h handler) deleteKnowledgeBase(c *gin.Context) {
	id := c.Param("id")
	err := h.deps.Knowledge.Delete(c.Request.Context(), userID(c), id)
	h.item(c, gin.H{"base_id": id, "deleted": true}, err)
}

func (h handler) searchKnowledge(c *gin.Context) {
	var req struct {
		Query string `json:"query"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Knowledge.Search(c.Request.Context(), userID(c), c.Param("id"), req.Query)
	h.item(c, value, err)
}

func (h handler) listKnowledgeDocuments(c *gin.Context) {
	values, err := h.deps.Knowledge.Documents(c.Request.Context(), userID(c), c.Param("id"))
	respondItems(h, c, values, err)
}

// uploadKnowledge 边接收边转发给 agent_flow，保存后立即返回，解析在后台进行。
func (h handler) uploadKnowledge(c *gin.Context) {
	part, ok := h.nextFile(c)
	if !ok {
		return
	}
	defer func() { _ = part.Close() }()
	saved, err := h.deps.Knowledge.Upload(c.Request.Context(), userID(c), c.Param("id"), part.FileName(), part)
	if err != nil {
		h.uploadError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"item": saved})
}

func (h handler) deleteKnowledgeDocument(c *gin.Context) {
	ref := knowledgeRef(c)
	err := h.deps.Knowledge.DeleteDocument(c.Request.Context(), ref)
	h.item(c, gin.H{"document_id": ref.DocumentID, "deleted": true}, err)
}

func (h handler) retryKnowledgeDocument(c *gin.Context) {
	value, err := h.deps.Knowledge.Retry(c.Request.Context(), knowledgeRef(c))
	h.item(c, value, err)
}

func (h handler) listKnowledgeChunks(c *gin.Context) {
	start, ok := number(c, "start", 0, 0, math.MaxInt32)
	if !ok {
		return
	}
	limit, ok := number(c, "limit", 20, 1, maxKnowledgePage)
	if !ok {
		return
	}
	value, err := h.deps.Knowledge.Preview(c.Request.Context(), knowledgeRef(c), start, limit)
	h.item(c, value, err)
}

func (h handler) downloadKnowledgeDocument(c *gin.Context) {
	name, content, err := h.deps.Knowledge.Download(c.Request.Context(), knowledgeRef(c))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	download(c, name, binaryType, content)
}
