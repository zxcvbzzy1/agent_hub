package plugins

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"

	"agenthub/internal/domain"
	"agenthub/internal/domain/asset"
	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/ident"
)

const (
	questionPending = "pending"
	closedReason    = "本次执行已结束"
)

// questionPlugin 处理智能体的提问：把提问和回答保存成聊天里的消息。
type questionPlugin struct {
	messages *chat.MessageService
	files    *asset.FileService
}

func (questionPlugin) Name() string { return "question" }

func (p questionPlugin) Register(r *kernel.Registry) {
	kernel.Add[task.Interaction](r, task.Interactions, p)
}

// question 是智能体的提问，字段与 agent_flow 的确认记录一致。
type question struct {
	ID        string        `json:"confirmation_id"`
	Status    string        `json:"status"`
	AgentID   string        `json:"agent_id"`
	CreatedAt clock.Seconds `json:"created_at"`
	Questions []struct {
		Question string `json:"question"`
	} `json:"questions"`
	Answer *struct {
		Answers []struct {
			Question string   `json:"question"`
			Selected []string `json:"selected_options"`
			Text     string   `json:"text"`
		} `json:"answers"`
		Attachments []struct {
			FileID string `json:"file_id"`
		} `json:"attachments"`
	} `json:"answer"`
	item map[string]any
}

func parseQuestion(item map[string]any) (question, error) {
	q := question{item: item}
	raw, err := json.Marshal(item)
	if err == nil {
		err = json.Unmarshal(raw, &q)
	}
	if err != nil {
		return q, fmt.Errorf("parse question: %w", err)
	}
	return q, nil
}

func (q question) title() string {
	titles := make([]string, 0, len(q.Questions))
	for _, one := range q.Questions {
		titles = append(titles, one.Question)
	}
	return strings.Join(titles, "\n\n")
}

func (q question) answerText() string {
	blocks := make([]string, 0, len(q.Answer.Answers))
	for _, one := range q.Answer.Answers {
		var parts []string
		if len(one.Selected) > 0 {
			parts = append(parts, strings.Join(one.Selected, "、"))
		}
		if one.Text != "" {
			parts = append(parts, one.Text)
		}
		blocks = append(blocks, one.Question+"\n回答："+strings.Join(parts, "；"))
	}
	return strings.Join(blocks, "\n\n")
}

func (q question) fileIDs() []string {
	ids := make([]string, 0, len(q.Answer.Attachments))
	for _, one := range q.Answer.Attachments {
		ids = append(ids, one.FileID)
	}
	return ids
}

func cardID(questionID string) string { return ident.Derive("question-card", questionID) }

// Kind 实现 task.Interaction。
func (questionPlugin) Kind() string { return task.KindQuestion }

// AnswerID 实现 task.Interaction。
func (questionPlugin) AnswerID(questionID string) string {
	return ident.Derive("question-answer", questionID)
}

// Answered 实现 task.Interaction。接口和运行事件都会保存回答，先到的生效。
func (p questionPlugin) Answered(c *domain.Ctx) error {
	q, err := parseQuestion(c.Task.Item)
	if err != nil {
		return err
	}
	return p.saveAnswer(c, q)
}

func (p questionPlugin) saveAnswer(c *domain.Ctx, q question) error {
	if q.Answer == nil {
		return nil
	}
	ids := q.fileIDs()
	if err := p.files.Describe(c, ids); err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	parts := []chat.Part{{Type: chat.PartText, Text: q.answerText()}}
	for _, file := range c.Asset.Files {
		parts = append(parts, chat.FilePart(file))
	}
	run := c.Task.Run
	answer, created, err := p.messages.SaveSystem(c, chat.SystemDraft{
		ID: p.AnswerID(q.ID), ConversationID: run.ConversationID(), SenderType: chat.SenderUser, SenderID: run.OwnerID(),
		RunID: run.ID(), ReplyTo: cardID(q.ID), Status: chat.StatusSent, Parts: parts, CreatedAt: clock.From(time.Now()),
		Metadata: map[string]any{"source": chat.SourceAnswer, "confirmation_id": q.ID, "related_run_id": run.ID()},
	})
	if err != nil {
		return err //nolint:wrapcheck // 同上
	}
	if created {
		p.files.Commit(c, ids)
	}
	p.messages.Announce(c, answer, ident.Derive(event.MessageCreated, answer.ID()))
	return nil
}

// Sync 实现 task.Interaction：更新提问卡片。问题已经有回答时，同时保存回答。
func (p questionPlugin) Sync(c *domain.Ctx) error {
	q, err := parseQuestion(c.Task.Event.Payload)
	if err != nil {
		return err
	}
	card, created, err := p.saveCard(c, q)
	if err != nil {
		return err
	}
	// 只允许从等待变成已处理，迟到的提问事件不会重新打开卡片。
	if !created && cardStatus(card) == questionPending && q.Status != questionPending {
		if err := p.updateCard(c, card, q.item); err != nil {
			return err
		}
	}
	p.messages.Announce(c, card, ident.Derive("question", q.ID, cardStatus(card)))
	return p.saveAnswer(c, q)
}

func (p questionPlugin) saveCard(c *domain.Ctx, q question) (*chat.Message, bool, error) {
	run := c.Task.Run
	return p.messages.SaveSystem(c, chat.SystemDraft{ //nolint:wrapcheck // 错误里已经写明步骤
		ID: cardID(q.ID), ConversationID: run.ConversationID(), SenderType: chat.SenderAgent, SenderID: q.AgentID,
		RunID: run.ID(), ReplyTo: run.MessageID(), Status: chat.StatusSent, CreatedAt: q.CreatedAt,
		Parts: []chat.Part{{Type: chat.PartText, Text: q.title()}},
		Metadata: map[string]any{"source": chat.SourceQuestion, "question": withoutArguments(q.item),
			"owner_user_id": run.OwnerID(), "related_run_id": run.ID()},
	})
}

func (p questionPlugin) updateCard(c *domain.Ctx, card *chat.Message, item map[string]any) error {
	metadata := maps.Clone(card.Metadata())
	metadata["question"] = withoutArguments(item)
	return p.messages.ReplaceMetadata(c, card, metadata) //nolint:wrapcheck // 同上
}

// Close 实现 task.Interaction：关闭还没有回答的提问。
func (p questionPlugin) Close(c *domain.Ctx) error {
	messages, err := p.messages.ListByRun(c, c.Task.Run.ID())
	if err != nil {
		return err //nolint:wrapcheck // 同上
	}
	for _, card := range messages {
		if card.Source() != chat.SourceQuestion || cardStatus(card) != questionPending {
			continue
		}
		item, _ := card.Metadata()["question"].(map[string]any)
		closed := withoutArguments(item)
		closed["status"], closed["reason"] = "cancelled", closedReason
		if err := p.updateCard(c, card, closed); err != nil {
			return err
		}
		p.messages.Announce(c, card, ident.Derive("question", card.ID(), "closed"))
	}
	return nil
}

func cardStatus(card *chat.Message) string {
	item, _ := card.Metadata()["question"].(map[string]any)
	return chat.TextOf(item, "status")
}

// withoutArguments 去掉与问题内容重复的工具参数。
func withoutArguments(item map[string]any) map[string]any {
	result := make(map[string]any, len(item))
	for key, value := range item {
		if key != "arguments" {
			result[key] = value
		}
	}
	return result
}
