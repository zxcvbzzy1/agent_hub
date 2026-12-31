package plugins

import (
	"strings"

	"agenthub/internal/domain/chat"
	"agenthub/internal/kernel"
)

// contentPlugin 让消息可以包含代码和修改对比。
type contentPlugin struct{}

func (contentPlugin) Name() string { return "content" }

func (contentPlugin) Register(r *kernel.Registry) {
	kernel.Add[chat.ContentType](r, chat.ContentTypes, code{})
	kernel.Add[chat.ContentType](r, chat.ContentTypes, diff{})
}

type code struct{}

func (code) Name() string { return "code" }

func (code) Check(part chat.Part) (bool, error) {
	return strings.TrimSpace(part.Text+part.Diff) != "", nil
}

func (code) Text(part chat.Part) string { return part.Text }

func (code) Note(chat.Part) string { return "" }

type diff struct{}

func (diff) Name() string { return "diff" }

func (diff) Check(part chat.Part) (bool, error) {
	return strings.TrimSpace(part.Text+part.Diff) != "", nil
}

func (diff) Text(part chat.Part) string { return part.Diff }

func (diff) Note(chat.Part) string { return "" }
