// Package artifact 定义上传的产物，以及打包下载时的文件名和内容。
package artifact

import (
	"encoding/base64"
	"fmt"
	"strings"

	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/shared/clock"
)

// MaxUpload 是上传产物的大小上限。
const MaxUpload = 20 << 20

// URLPrefix 是上传产物的访问地址前缀。
const URLPrefix = "/api/im/artifacts/"

// Artifact 是用户上传的产物，例如头像。
type Artifact struct {
	ID          string        `json:"artifact_id"`
	OwnerID     string        `json:"owner_user_id"`
	Name        string        `json:"filename"`
	ContentType string        `json:"content_type"`
	Size        int64         `json:"size"`
	CreatedAt   clock.Seconds `json:"created_at"`
}

// Inline 是消息里的一个产物，内容来自前端提交的卡片数据。
type Inline struct {
	Type         string `json:"type"`
	Title        string `json:"title"`
	Content      string `json:"content"`
	After        string `json:"after"`
	HTML         string `json:"html"`
	URL          string `json:"url"`
	Format       string `json:"format"`
	MimeType     string `json:"mime_type"`
	DeploymentID string `json:"deployment_id"`
}

// ContentID 返回图片引用的上传产物编号。
func (a Inline) ContentID() string {
	_, rest, found := strings.Cut(a.URL, URLPrefix)
	if a.Type != "image" || !found {
		return ""
	}
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// Folder 返回部署产物在压缩包里的目录名。
func (a Inline) Folder(index int) string { return a.name(fmt.Sprintf("deploy-%d", index)) }

// Export 返回产物在压缩包里的文件名和内容。
func (a Inline) Export(index int) (string, []byte) {
	switch a.Type {
	case "document":
		return withExtension(a.name(fmt.Sprintf("document-%d", index)), a.extension()), []byte(a.Content)
	case "diff":
		text := a.After
		if text == "" {
			text = a.Content
		}
		return withExtension(a.name(fmt.Sprintf("diff-%d", index)), "diff"), []byte(text)
	case "web":
		if a.HTML == "" && a.URL != "" {
			return fmt.Sprintf("web-%d.url.txt", index), []byte(a.URL)
		}
		return withExtension(a.name(fmt.Sprintf("web-%d", index)), "html"), []byte(a.HTML)
	case "image":
		return a.image(index)
	}
	text := a.Content
	if text == "" {
		text = a.URL
	}
	return withExtension(a.name(fmt.Sprintf("artifact-%d", index)), "txt"), []byte(text)
}

func (a Inline) image(index int) (string, []byte) {
	header, encoded, found := strings.Cut(a.URL, ";base64,")
	if mimeType, isData := strings.CutPrefix(header, "data:"); found && isData {
		if raw, err := base64.StdEncoding.DecodeString(encoded); err == nil {
			_, extension, _ := strings.Cut(mimeType, "/")
			extension, _, _ = strings.Cut(extension, "+")
			return withExtension(a.name(fmt.Sprintf("image-%d", index)), extension), raw
		}
	}
	return fmt.Sprintf("image-%d.url.txt", index), []byte(a.URL)
}

func (a Inline) name(fallback string) string {
	if strings.TrimSpace(a.Title) == "" {
		return fallback
	}
	return file.CleanName(strings.Map(func(r rune) rune {
		if strings.ContainsRune(`:*?"<>|`, r) {
			return '_'
		}
		return r
	}, a.Title))
}

func (a Inline) extension() string {
	if a.Format != "" {
		return a.Format
	}
	switch a.MimeType {
	case "text/markdown":
		return "md"
	case "text/html":
		return "html"
	case "application/json":
		return "json"
	}
	return "txt"
}

func withExtension(name, extension string) string {
	if strings.Contains(name, ".") || extension == "" {
		return name
	}
	return name + "." + extension
}
