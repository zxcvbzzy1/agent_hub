package chat

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// 这里是派发子会话用到的会话和消息操作：子会话名单、来源会话里的卡片、送回的结果，以及供主智能体查看的内容。

const (
	// resultLimit 是送回来源会话的结果，以及查看多条消息时每条的字数上限；fullTextLimit 是查看单条消息时每次的上限。
	resultLimit   = 8000
	fullTextLimit = 20000
	// maxResultStreak 是用户没有发消息时，结果最多连续唤醒主智能体的次数。
	maxResultStreak = 20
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

// LoadChildren 读取流程里的会话派发的子会话。
func (s *ConversationService) LoadChildren(c *domain.Ctx) error {
	children, err := s.Children(c, c.User.ID, c.Request.ConversationID)
	if err != nil {
		return err
	}
	c.Chat.Children = nil
	for _, child := range children {
		c.Chat.Children = append(c.Chat.Children, domain.Child{ID: child.ID(), Title: child.Title()})
	}
	return nil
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

// AskedByLead 判断任务有没有处理过主智能体发来的消息。只有这样的任务才把结果送回来源会话。
// 还在排队的消息会由下一轮处理；任务失败时没有下一轮，所以也算在内，否则主智能体不知道消息没有处理。
func (s *MessageService) AskedByLead(c *domain.Ctx) (bool, error) {
	if c.Task.Run == nil {
		return false, domain.Missing("Task.Run")
	}
	finished := c.Task.Run.Status() == interfaces.RunFinished
	messages, err := s.ListByRun(c, c.Task.Run.ID())
	return slices.ContainsFunc(messages, func(one *Message) bool {
		return one.Source() == SourceLead && (!finished || !one.Queued())
	}), err
}

// ResultDraft 返回送回来源会话的结果。failure 不为空表示任务失败。
func (s *MessageService) ResultDraft(c *domain.Ctx, child *Conversation, status, failure string) (MessageDraft, error) {
	runID, text := c.Task.Run.ID(), "没有完成："+failure
	if status == interfaces.RunFinished {
		reply, err := s.Find(c, replyID(runID))
		if err != nil {
			return MessageDraft{}, err
		}
		text = emptyReply
		if reply != nil {
			text = reply.contextText()
			if short, cut := cutText(text, resultLimit); cut {
				text = short + fmt.Sprintf("\n…（内容较长，已截断。需要全文时用 read_conversation 读取，message_id: %s）", reply.ID())
			}
		}
	}
	return MessageDraft{ConversationID: child.OriginID(), ClientID: ident.Derive("conversation-result", runID), Source: SourceResult,
		Parts: []Part{{Type: PartText, Text: fmt.Sprintf("【子会话结果】%s（conversation_id: %s）\n%s", child.Title(), child.ID(), text)}},
		Extra: map[string]any{"result": map[string]any{"conversation_id": child.ID(), "title": child.Title(),
			"agent_id": c.Task.Run.LeadAgentID(), "run_id": runID, "status": status}}}, nil
}

// ResultsExhausted 判断结果是不是已经连续多次唤醒主智能体，而用户一直没有发消息。
func (s *MessageService) ResultsExhausted(ctx context.Context, conversationID string) (bool, error) {
	records, _, err := s.deps.Messages.ListWindow(ctx, conversationID, "", MaxWindow)
	if err != nil {
		return false, fmt.Errorf("list messages: %w", err)
	}
	streak := 0
	for _, message := range slices.Backward(s.restoreAll(records)) {
		if message.data.SenderType != SenderUser {
			continue
		}
		if message.Source() != SourceResult {
			break
		}
		streak++
	}
	return streak >= maxResultStreak, nil
}

func cutText(text string, limit int) (string, bool) {
	runes := []rune(text)
	if len(runes) <= limit {
		return text, false
	}
	return string(runes[:limit]), true
}

// Excerpt 返回供主智能体查看的最近几条消息，每条最多 resultLimit 个字。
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

// sender 返回发送方的说明，供主智能体区分是谁发的。
func (m *Message) sender() string {
	switch {
	case m.data.SenderType == SenderAgent:
		return "智能体 " + strings.TrimSpace(m.data.SenderID)
	case m.Source() == SourceLead:
		return "主智能体"
	default:
		return "用户"
	}
}
