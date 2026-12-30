package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/agent"
	"agenthub/internal/shared/fault"
)

const (
	maxManifest = 2 << 20
	partHeaders = 2 << 10
)

// maxImportBody 包括文件内容、清单和每个文件的表单头。
var maxImportBody = agent.ImportLimits.TotalBytes + maxManifest + int64(agent.ImportLimits.Files)*partHeaders

func (h handler) getWorkspace(c *gin.Context) {
	conv, err := h.deps.Conversations.Get(c.Request.Context(), userID(c), c.Param("id"))
	if err != nil {
		h.errs.write(c, err)
		return
	}
	item(c, gin.H{"path": conv.WorkspacePath(), "created": conv.WorkspaceID() != "", "limits": agent.ImportLimits})
}

// importWorkspace 接收一个目录。表单先是 manifest，里面的 paths 与后面的 files 一一对应。
func (h handler) importWorkspace(c *gin.Context) {
	if _, err := h.deps.Conversations.Get(c.Request.Context(), userID(c), c.Param("id")); err != nil {
		h.errs.write(c, err)
		return
	}
	reader, err := c.Request.MultipartReader()
	if err != nil {
		abort(c, http.StatusUnprocessableEntity, "请用表单上传目录")
		return
	}
	directory, err := os.MkdirTemp("", "agenthub-import-")
	if err != nil {
		h.errs.write(c, fmt.Errorf("create import directory: %w", err))
		return
	}
	defer func() { _ = os.RemoveAll(directory) }()
	files, err := receiveDirectory(reader, directory)
	if err != nil {
		h.uploadError(c, err)
		return
	}
	conv, err := h.deps.Flows.ImportWorkspace(c.Request.Context(), userID(c), c.Param("id"), files)
	h.item(c, conv, err)
}

// receiveDirectory 把文件逐个写到临时目录。标准库的表单解析最多接受 1000 个文件，所以自己读取。
func receiveDirectory(reader *multipart.Reader, directory string) ([]agent.ImportFile, error) {
	paths, err := readManifest(reader)
	if err != nil {
		return nil, err
	}
	files := make([]agent.ImportFile, 0, len(paths))
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read import part: %w", err)
		}
		if part.FormName() != "files" {
			continue
		}
		if len(files) >= len(paths) {
			return nil, fault.Invalid("目录清单与文件数量不一致")
		}
		item, err := spool(part, filepath.Join(directory, strconv.Itoa(len(files))))
		if err != nil {
			return nil, err
		}
		item.Path = paths[len(files)]
		files = append(files, item)
	}
	if len(files) != len(paths) {
		return nil, fault.Invalid("目录清单与文件数量不一致")
	}
	return files, nil
}

func readManifest(reader *multipart.Reader) ([]string, error) {
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "manifest" {
		return nil, fault.Invalid("缺少目录清单")
	}
	var manifest struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(io.LimitReader(part, maxManifest)).Decode(&manifest); err != nil {
		return nil, fault.Invalid("目录清单过大或格式错误")
	}
	if len(manifest.Paths) > agent.ImportLimits.Files {
		return nil, fault.New(fault.KindTooLarge, "目录里的文件数量超过上限")
	}
	return manifest.Paths, nil
}

func spool(part *multipart.Part, target string) (agent.ImportFile, error) {
	file, err := os.Create(target) //nolint:gosec // 路径由服务端生成
	if err != nil {
		return agent.ImportFile{}, fmt.Errorf("create import file: %w", err)
	}
	size, err := io.Copy(file, io.LimitReader(part, agent.ImportLimits.FileBytes+1))
	if err := errors.Join(err, file.Close()); err != nil {
		return agent.ImportFile{}, fmt.Errorf("save import file: %w", err)
	}
	if size > agent.ImportLimits.FileBytes {
		return agent.ImportFile{}, fault.New(fault.KindTooLarge, "目录里有文件超过大小上限")
	}
	return agent.ImportFile{Size: size, Open: func() (io.ReadCloser, error) { return os.Open(target) }}, nil //nolint:gosec // 同上
}

func (h handler) applyEdit(c *gin.Context) {
	value, err := h.deps.Flows.ApplyEdit(c.Request.Context(), userID(c), c.Param("id"), c.Param("edit_id"))
	h.item(c, value, err)
}

func (h handler) saveText(c *gin.Context) {
	var req struct {
		Path    string `json:"file_path" binding:"required"`
		Content string `json:"content"`
		BaseSHA string `json:"base_sha"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.SaveText(c.Request.Context(), userID(c), c.Param("id"), req.Path, req.Content, req.BaseSHA)
	h.item(c, value, err)
}

func (h handler) fileHistory(c *gin.Context) {
	value, err := h.deps.Flows.FileHistory(c.Request.Context(), userID(c), c.Param("id"), c.Query("file_path"))
	h.item(c, value, err)
}

func (h handler) revertFile(c *gin.Context) {
	var req struct {
		Path    string `json:"file_path" binding:"required"`
		Version int    `json:"version" binding:"required"`
	}
	if !bindJSON(c, &req) {
		return
	}
	value, err := h.deps.Flows.RevertFile(c.Request.Context(), userID(c), c.Param("id"), req.Path, req.Version)
	h.item(c, value, err)
}
