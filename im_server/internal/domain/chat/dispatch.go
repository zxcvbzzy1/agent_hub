package chat

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// 这里是派发子会话用到的会话和消息操作：子会话名单、来源会话里的卡片，以及供智能体查看的内容。

const (
	// resultLimit 是送回的结果，以及查看多条消息时每条的字数上限；fullTextLimit 是查看单条消息时每次的上限。
	resultLimit   = 8000
	fullTextLimit = 20000
)

// CardWaiting 是子会话卡片特有的状态，表示等待用户审批或回答，其他状态和任务相同。
const CardWaiting = "waiting"

func dispatchCardID(conversationID string) string {
	return ident.Derive("dispatch-card", conversationID)
}

// Children 返回会话派发的子会话，先派发的在前。
func (s *ConversationService) Children(ctx context.Context, userID, originID string) ([]*Conversation, error) {
	records, err := s.deps.Conversations.ListOwned(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	var children []*Conversation
	for _, record := range records {
		if record.Dispatched && record.OriginID == originID {
			children = append(children, &Conversation{data: record})
		}
	}
	slices.SortStableFunc(children, func(a, b *Conversation) int { return cmp.Compare(a.data.CreatedAt, b.data.CreatedAt) })
	return children, nil
}

// DetachChildren 在删除来源会话时，把子会话变成普通会话。
func (s *ConversationService) DetachChildren(c *domain.Ctx) error {
	conversation, err := ConversationOf(c)
	if err != nil {
		return err
	}
	if err := s.deps.Conversations.Detach(c, conversation.OwnerID(), conversation.ID()); err != nil {
		return fmt.Errorf("detach children: %w", err)
	}
	return nil
}

// FindUnusedDirectories 找出删除会话以后可以一起删除的目录。来源会话和子会话共用目录，最后一个会话删除时才删除目录。
func (s *ConversationService) FindUnusedDirectories(c *domain.Ctx) error {
	conversation, err := ConversationOf(c)
	if err != nil {
		return err
	}
	c.Chat.Unused = nil
	for _, id := range conversation.systemDirectories() {
		used, err := s.deps.Conversations.WorkspaceInUse(c, conversation.OwnerID(), id, conversation.ID())
		if err != nil {
			return fmt.Errorf("check workspace: %w", err)
		}
		if !used {
			c.Chat.Unused = append(c.Chat.Unused, id)
		}
	}
	return nil
}

// SaveDispatchCard 在来源会话里显示子会话卡片，之后由子会话的任务更新状态。已经保存过时不修改。
func (s *MessageService) SaveDispatchCard(c *domain.Ctx, child *Conversation) error {
	run := c.Task.Run
	message, _, err := s.SaveSystem(c, SystemDraft{
		ID: dispatchCardID(child.ID()), ConversationID: run.ConversationID(), SenderType: SenderAgent,
		SenderID: run.LeadAgentID(), RunID: run.ID(), ReplyTo: run.MessageID(), Status: StatusSent, CreatedAt: s.deps.now(),
		Parts: []Part{{Type: PartText, Text: fmt.Sprintf("派发了子会话「%s」（conversation_id: %s）", child.Title(), child.ID())}},
		Metadata: map[string]any{"source": SourceDispatch, "owner_user_id": run.OwnerID(), "related_run_id": run.ID(),
			"dispatch": map[string]any{"conversation_id": child.ID(), "title": child.Title(), "agent_id": child.LeadAgentID(),
				"run_id": "", "status": interfaces.RunPending}},
	})
	if err != nil {
		return err
	}
	s.Announce(c, message, createdID(message))
	return nil
}

// FollowDispatch 让卡片显示子会话当前的任务和状态。来源会话重新生成过回复时，卡片可能已经不在。
func (s *MessageService) FollowDispatch(c *domain.Ctx, conversationID, runID, status string) error {
	message, err := s.Find(c, dispatchCardID(conversationID))
	if err != nil || message == nil {
		return err
	}
	card, _ := message.Metadata()["dispatch"].(map[string]any)
	if TextOf(card, "run_id") != runID || TextOf(card, "status") != status {
		card = maps.Clone(card)
		card["run_id"], card["status"] = runID, status
		metadata := maps.Clone(message.Metadata())
		metadata["dispatch"] = card
		if err := s.ReplaceMetadata(c, message, metadata); err != nil {
			return err
		}
	}
	eventID := ""
	if status != interfaces.RunRunning && status != CardWaiting { // 结束状态只通知一次，其他状态可能反复出现
		eventID = ident.Derive("dispatch-card", runID, status)
	}
	s.Announce(c, message, eventID)
	return nil
}

func cutText(text string, limit int) (string, bool) {
	runes := []rune(text)
	if len(runes) <= limit {
		return text, false
	}
	return string(runes[:limit]), true
}

// Excerpt 返回供智能体查看的最近几条消息，每条最多 resultLimit 个字。
func (s *MessageService) Excerpt(ctx context.Context, conversationID string, count int) ([]any, error) {
	records, _, err := s.deps.Messages.ListWindow(ctx, conversationID, "", max(1, min(count, MaxWindow)))
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	items := make([]any, 0, len(records)) // 要转换成 protobuf 的 Struct，只能用 []any
	for _, message := range s.restoreAll(records) {
		text := message.contextText()
		short, cut := cutText(text, resultLimit)
		item := map[string]any{"message_id": message.ID(), "from": message.sender(), "content": short}
		if cut {
			item["truncated"], item["total"] = true, len([]rune(text))
		}
		items = append(items, item)
	}
	return items, nil
}

// FullText 从 offset 开始返回一条消息的内容，没有读完时带上下一次的位置。
func (s *MessageService) FullText(ctx context.Context, conversationID, id string, offset int) (map[string]any, error) {
	message, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if message.ConversationID() != conversationID {
		return nil, fault.NotFound("消息不存在")
	}
	runes := []rune(message.contextText())
	start := max(0, min(offset, len(runes)))
	end := min(start+fullTextLimit, len(runes))
	item := map[string]any{"message_id": id, "from": message.sender(), "content": string(runes[start:end]), "total": len(runes)}
	if end < len(runes) {
		item["next_offset"] = end
	}
	return item, nil
}
