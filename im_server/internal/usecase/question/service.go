// Package question 处理智能体的提问：保存提问卡片，提交用户的回答。
package question

import (
	"context"
	"fmt"
	"strings"

	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

const closedReason = "本次执行已结束"

// Service 实现提问和回答。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

func cardID(questionID string) string   { return ident.Derive("question-card", questionID) }
func answerID(questionID string) string { return ident.Derive("question-answer", questionID) }

// Answer 提交回答。同一个问题只有第一次回答有效，重复提交返回已有的结果。
func (s *Service) Answer(ctx context.Context, userID, runID, questionID string, answers []run.Answer,
	fileIDs []string) (map[string]any, message.Message, error) {
	task, err := s.deps.Runs.FindOwned(ctx, runID, userID)
	if err != nil {
		return nil, message.Message{}, fmt.Errorf("find run: %w", err)
	}
	if len(fileIDs) > message.MaxAttachments {
		return nil, message.Message{}, fault.Invalid("每次最多 10 个附件")
	}
	// 先登记附件，回答在 agent_flow 校验通过后才保存成消息。
	draft := message.Message{ID: answerID(questionID), ConversationID: task.ConversationID, Parts: fileParts(fileIDs)}
	if _, err := s.deps.Attachments.Attach(ctx, userID, draft); err != nil {
		return nil, message.Message{}, fmt.Errorf("attach files: %w", err)
	}
	inputs, err := s.upload(ctx, userID, fileIDs)
	if err != nil {
		return nil, message.Message{}, err
	}
	item, err := s.deps.Runner.AnswerQuestion(ctx, runID, questionID, answers, inputs)
	if err != nil {
		return nil, message.Message{}, fmt.Errorf("answer question: %w", err)
	}
	question, err := run.ParseQuestion(item)
	if err != nil {
		return nil, message.Message{}, fmt.Errorf("parse question: %w", err)
	}
	saved, err := s.saveAnswer(ctx, task, question)
	if err != nil {
		return nil, message.Message{}, err
	}
	hydrated, err := s.deps.Attachments.Hydrate(ctx, []message.Message{saved})
	if err != nil {
		return nil, message.Message{}, fmt.Errorf("hydrate answer: %w", err)
	}
	return item, hydrated[0], nil
}

func (s *Service) upload(ctx context.Context, userID string, ids []string) ([]run.InputFile, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	records, err := s.deps.Files.GetMany(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get files: %w", err)
	}
	if err := s.deps.Uploader.Upload(ctx, userID, records); err != nil {
		return nil, fmt.Errorf("upload files: %w", err)
	}
	byID := make(map[string]file.File, len(records))
	for _, record := range records {
		byID[record.ID] = record
	}
	inputs := make([]run.InputFile, 0, len(ids))
	for _, id := range ids {
		inputs = append(inputs, run.InputFile{FileID: id, SHA256: byID[id].SHA256})
	}
	return inputs, nil
}

func fileParts(ids []string) []message.Part {
	parts := make([]message.Part, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, message.Part{Type: message.PartFile, FileID: id})
	}
	return parts
}

// saveAnswer 按固定编号保存回答。接口和运行事件都会调用，先到的生效。
func (s *Service) saveAnswer(ctx context.Context, task run.Run, question run.Question) (message.Message, error) {
	id := answerID(question.ID)
	saved, err := s.deps.Messages.Get(ctx, id)
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return message.Message{}, fmt.Errorf("get answer: %w", err)
	}
	if err != nil {
		if saved, err = s.insertAnswer(ctx, task, question, id); err != nil {
			return message.Message{}, err
		}
	}
	return saved, s.publish(ctx, saved, ident.Derive(event.MessageCreated, id))
}

func (s *Service) insertAnswer(ctx context.Context, task run.Run, question run.Question, id string) (message.Message, error) {
	now := clock.From(s.deps.Now())
	fileIDs := make([]string, 0, len(question.Answer.Attachments))
	for _, item := range question.Answer.Attachments {
		fileIDs = append(fileIDs, item.FileID)
	}
	draft := message.Message{
		ID: id, ConversationID: task.ConversationID, SenderType: message.SenderUser, SenderID: task.OwnerID,
		Parts: append([]message.Part{{Type: message.PartText, Text: answerText(question)}}, fileParts(fileIDs)...),
		RunID: task.ID, ReplyTo: cardID(question.ID), Status: message.StatusSent, CreatedAt: now, UpdatedAt: now,
		Metadata: map[string]any{"source": message.SourceAnswer, "confirmation_id": question.ID, "related_run_id": task.ID},
	}
	items, err := s.deps.Attachments.Hydrate(ctx, []message.Message{draft})
	if err != nil {
		return message.Message{}, fmt.Errorf("fill attachments: %w", err)
	}
	err = s.deps.Messages.Insert(ctx, items[0])
	if fault.Is(err, fault.KindConflict) {
		saved, err := s.deps.Messages.Get(ctx, id)
		if err != nil {
			return message.Message{}, fmt.Errorf("get saved answer: %w", err)
		}
		return saved, nil
	}
	if err != nil {
		return message.Message{}, fmt.Errorf("insert answer: %w", err)
	}
	s.deps.Attachments.Commit(ctx, items[0])
	return items[0], nil
}

func answerText(question run.Question) string {
	blocks := make([]string, 0, len(question.Answer.Answers))
	for _, item := range question.Answer.Answers {
		var parts []string
		if len(item.Selected) > 0 {
			parts = append(parts, strings.Join(item.Selected, "、"))
		}
		if item.Text != "" {
			parts = append(parts, item.Text)
		}
		blocks = append(blocks, item.Question+"\n回答："+strings.Join(parts, "；"))
	}
	return strings.Join(blocks, "\n\n")
}

// Sync 按运行事件更新提问卡片。问题已经有回答时，同时保存回答。
func (s *Service) Sync(ctx context.Context, task run.Run, item map[string]any) error {
	question, err := run.ParseQuestion(item)
	if err != nil {
		return fmt.Errorf("parse question: %w", err)
	}
	card, err := s.deps.Messages.Get(ctx, cardID(question.ID))
	switch {
	case fault.Is(err, fault.KindNotFound):
		if card, err = s.insertCard(ctx, task, question, item); err != nil {
			return err
		}
	case err != nil:
		return fmt.Errorf("get question card: %w", err)
	case status(card) == run.QuestionPending && question.Status != run.QuestionPending:
		// 只允许从等待变成已处理，迟到的提问事件不会重新打开卡片。
		if card, err = s.updateCard(ctx, card, item); err != nil {
			return err
		}
	}
	if err := s.publish(ctx, card, ident.Derive("question", question.ID, status(card))); err != nil {
		return err
	}
	if question.Answer == nil {
		return nil
	}
	_, err = s.saveAnswer(ctx, task, question)
	return err
}

func status(card message.Message) string {
	question, _ := card.Metadata["question"].(map[string]any)
	value, _ := question["status"].(string)
	return value
}

func (s *Service) insertCard(ctx context.Context, task run.Run, question run.Question, item map[string]any) (message.Message, error) {
	titles := make([]string, 0, len(question.Questions))
	for _, one := range question.Questions {
		titles = append(titles, one.Question)
	}
	card := message.Message{
		ID: cardID(question.ID), ConversationID: task.ConversationID, SenderType: message.SenderAgent,
		SenderID: question.AgentID, Parts: []message.Part{{Type: message.PartText, Text: strings.Join(titles, "\n\n")}},
		RunID: task.ID, ReplyTo: task.MessageID, Status: message.StatusSent, CreatedAt: question.CreatedAt,
		UpdatedAt: question.CreatedAt, Metadata: map[string]any{
			"source": message.SourceQuestion, "question": view(item), "owner_user_id": task.OwnerID, "related_run_id": task.ID,
		},
	}
	if err := s.deps.Messages.Insert(ctx, card); err != nil && !fault.Is(err, fault.KindConflict) {
		return message.Message{}, fmt.Errorf("insert question card: %w", err)
	}
	return card, nil
}

func (s *Service) updateCard(ctx context.Context, card message.Message, item map[string]any) (message.Message, error) {
	metadata := make(map[string]any, len(card.Metadata))
	for key, value := range card.Metadata {
		metadata[key] = value
	}
	metadata["question"] = view(item)
	if err := s.deps.Messages.SetMetadata(ctx, card.ID, metadata); err != nil {
		return message.Message{}, fmt.Errorf("update question card: %w", err)
	}
	card.Metadata = metadata
	return card, nil
}

// view 去掉与问题内容重复的工具参数。
func view(item map[string]any) map[string]any {
	result := make(map[string]any, len(item))
	for key, value := range item {
		if key != "arguments" {
			result[key] = value
		}
	}
	return result
}

// Close 在任务结束后关闭还没有回答的提问。
func (s *Service) Close(ctx context.Context, task run.Run) error {
	items, err := s.deps.Messages.ListByRun(ctx, task.ID)
	if err != nil {
		return fmt.Errorf("list run messages: %w", err)
	}
	for _, card := range items {
		if card.Source() != message.SourceQuestion || status(card) != run.QuestionPending {
			continue
		}
		question, _ := card.Metadata["question"].(map[string]any)
		closed := view(question)
		closed["status"], closed["reason"] = "cancelled", closedReason
		if card, err = s.updateCard(ctx, card, closed); err != nil {
			return err
		}
		if err := s.publish(ctx, card, ident.Derive("question", card.ID, "closed")); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) publish(ctx context.Context, m message.Message, eventID string) error {
	if err := s.deps.Events.Publish(ctx, event.Event{
		ID: eventID, Name: event.MessageCreated, ConversationID: m.ConversationID, RunID: m.RunID, MessageID: m.ID,
		Payload: map[string]any{"message": m},
	}); err != nil {
		return fmt.Errorf("publish question message: %w", err)
	}
	return nil
}
