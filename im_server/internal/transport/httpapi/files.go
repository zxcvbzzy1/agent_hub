package httpapi

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/legacy/domain/artifact"
	"agenthub/internal/legacy/domain/file"
)

const (
	binaryType     = "application/octet-stream"
	multipartExtra = 1 << 20
	// base64 编码后的大小约为原来的 4/3，再留出其他字段的空间。
	maxArtifactBody = artifact.MaxUpload/3*4 + multipartExtra
)

// uploadFile 边接收边写入，不在内存或临时目录里保存整个文件。
func (h handler) uploadFile(c *gin.Context) {
	part, ok := h.nextFile(c)
	if !ok {
		return
	}
	defer func() { _ = part.Close() }()
	contentType := part.Header.Get("Content-Type")
	if contentType == "" {
		contentType = binaryType
	}
	saved, err := h.deps.Files.Upload(c.Request.Context(), userID(c), part.FileName(), contentType, part)
	if err != nil {
		h.uploadError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"item": saved})
}

func (h handler) nextFile(c *gin.Context) (*multipart.Part, bool) {
	reader, err := c.Request.MultipartReader()
	if err != nil {
		abort(c, http.StatusUnprocessableEntity, "请用表单上传文件")
		return nil, false
	}
	for {
		part, err := reader.NextPart()
		if err != nil {
			if errors.Is(err, io.EOF) {
				abort(c, http.StatusUnprocessableEntity, "没有选择文件")
			} else {
				h.uploadError(c, err)
			}
			return nil, false
		}
		if part.FormName() == "file" {
			return part, true
		}
	}
}

func (h handler) uploadError(c *gin.Context, err error) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		abort(c, http.StatusRequestEntityTooLarge, "文件超过大小上限")
	case errors.Is(err, io.ErrUnexpectedEOF):
		abort(c, http.StatusBadRequest, "上传中断，请重试")
	default:
		h.errs.write(c, err)
	}
}

func (h handler) listFiles(c *gin.Context) {
	limit, ok := number(c, "limit", 50, 1, 100)
	if !ok {
		return
	}
	page, err := h.deps.Files.List(c.Request.Context(), userID(c), c.Query("before"), limit)
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": orEmpty(page.Items), "has_more": page.HasMore})
}

func (h handler) downloadFile(c *gin.Context) {
	record, content, err := h.deps.Files.Download(c.Request.Context(), userID(c), c.Param("id"))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	download(c, record.Name, binaryType, content)
}

func (h handler) deleteFile(c *gin.Context) {
	var record file.File
	record, err := h.deps.Files.Delete(c.Request.Context(), userID(c), c.Param("id"))
	h.item(c, record, err)
}

func (h handler) uploadArtifact(c *gin.Context) {
	var req struct {
		Name        string `json:"filename" binding:"required"`
		Content     string `json:"content_base64" binding:"required"`
		ContentType string `json:"content_type"`
	}
	if !bindJSON(c, &req) {
		return
	}
	content, err := base64.StdEncoding.DecodeString(req.Content)
	if err != nil {
		abort(c, http.StatusBadRequest, "content_base64 无法解码")
		return
	}
	if req.ContentType == "" {
		req.ContentType = binaryType
	}
	saved, err := h.deps.Artifacts.Upload(c.Request.Context(), userID(c), req.Name, req.ContentType, content)
	if err != nil {
		h.errs.write(c, err)
		return
	}
	item(c, artifactView(saved))
}

type artifactResponse struct {
	artifact.Artifact
	URL string `json:"url"`
}

func artifactView(a artifact.Artifact) artifactResponse {
	return artifactResponse{Artifact: a, URL: artifact.URLPrefix + a.ID}
}

func (h handler) listArtifacts(c *gin.Context) {
	saved, err := h.deps.Artifacts.List(c.Request.Context(), userID(c))
	views := make([]artifactResponse, 0, len(saved))
	for _, one := range saved {
		views = append(views, artifactView(one))
	}
	respondItems(h, c, views, err)
}

func (h handler) getArtifact(c *gin.Context) {
	record, content, err := h.deps.Artifacts.Open(c.Request.Context(), userID(c), c.Param("id"))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	download(c, record.Name, record.ContentType, content)
}

func (h handler) bundleArtifacts(c *gin.Context) {
	var req struct {
		Artifacts []artifact.Inline `json:"artifacts"`
		Name      string            `json:"filename"`
	}
	if !bindJSON(c, &req) {
		return
	}
	content, err := h.deps.Artifacts.Bundle(c.Request.Context(), userID(c), req.Artifacts)
	if err != nil {
		h.errs.write(c, err)
		return
	}
	if req.Name == "" {
		req.Name = "artifacts.zip"
	}
	download(c, file.CleanName(req.Name), "application/zip", readSeekCloser{bytes.NewReader(content)})
}

type readSeekCloser struct{ io.ReadSeeker }

func (readSeekCloser) Close() error { return nil }
