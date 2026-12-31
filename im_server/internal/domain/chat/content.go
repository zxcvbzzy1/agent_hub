package chat

import (
	"fmt"
	"strings"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/fault"
)

// 会话业务自带的内容类型，其他类型由插件提供。
const (
	PartText = "text"
	PartFile = "file"
	// PartArtifact 是智能体展示的产物，由产物插件提供。
	PartArtifact = "artifact"
)

// Part 是消息的一段内容。
type Part = interfaces.PartRecord

// ContentType 说明怎样处理一种内容。
type ContentType interface {
	Name() string
	// Check 检查用户提交的内容，返回里面是否有东西。不允许用户提交的类型返回错误。
	Check(part Part) (filled bool, err error)
	// Text 返回发给智能体的文字，没有文字时为空。
	Text(part Part) string
	// Note 返回历史消息里的说明，例如附件的名称。
	Note(part Part) string
}

// ArtifactFormat 说明一种产物的内容放在消息的哪个字段。没有对应的格式时放链接。
type ArtifactFormat interface {
	Name() string
	Fill(part *Part, data map[string]any)
}

// 会话业务的扩展点。
var (
	ContentTypes    = kernel.NewPoint[ContentType]("chat.content-type")
	ArtifactFormats = kernel.NewPoint[ArtifactFormat]("chat.artifact-format")
)

// UnsupportedContent 表示这种内容不能由用户提交。
func UnsupportedContent(name string) error { return fault.Invalid("不支持的内容类型: " + name) }

// contents 查找内容类型，先找自带的，再找插件提供的。
type contents struct{ registry *kernel.Registry }

func (c contents) find(name string) (ContentType, bool) {
	for _, one := range append([]ContentType{textContent{}, fileContent{}}, kernel.All(c.registry, ContentTypes)...) {
		if one.Name() == name {
			return one, true
		}
	}
	return nil, false
}

func (c contents) check(part Part) (bool, error) {
	kind, found := c.find(part.Type)
	if !found {
		return false, UnsupportedContent(part.Type)
	}
	return kind.Check(part) //nolint:wrapcheck // 错误直接展示给用户
}

// collect 用 read 读取每段内容，去掉空的。
func (c contents) collect(parts []Part, read func(ContentType, Part) string) []string {
	var chunks []string
	for _, part := range parts {
		if kind, found := c.find(part.Type); found {
			if text := read(kind, part); text != "" {
				chunks = append(chunks, text)
			}
		}
	}
	return chunks
}

type textContent struct{}

func (textContent) Name() string { return PartText }

func (textContent) Check(part Part) (bool, error) {
	return strings.TrimSpace(part.Text+part.Diff) != "", nil
}

func (textContent) Text(part Part) string { return part.Text }

func (textContent) Note(Part) string { return "" }

type fileContent struct{}

func (fileContent) Name() string { return PartFile }

func (fileContent) Check(part Part) (bool, error) {
	if part.FileID == "" {
		return false, fault.Invalid("附件缺少 file_id")
	}
	return true, nil
}

func (fileContent) Text(Part) string { return "" }

func (fileContent) Note(part Part) string {
	return fmt.Sprintf("[附件] %s（file_id: %s）", part.Name, part.FileID)
}
