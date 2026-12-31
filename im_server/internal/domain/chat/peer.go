package chat

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// 来源会话和它派发的子会话是一组，组里的会话可以互相发消息。这里是组里的名单、发出的消息和送回的结果。

// maxAutomatic 是用户一直没有发消息时，一个会话最多连续收到多少条智能体发来的消息，避免会话之间一直互相唤醒。
const maxAutomatic = 20

// GroupID 返回这一组的来源会话。
func (c *Conversation) GroupID() string {
	if c.data.Dispatched {
		return c.data.OriginID
	}
	return c.data.ID
}

// Group 返回同一组的全部会话，来源会话在最前面。
func (s *ConversationService) Group(ctx context.Context, userID, originID string) ([]*Conversation, error) {
	origin, err := s.Get(ctx, userID, originID)
	if err != nil {
		return nil, err
	}
	children, err := s.Children(ctx, userID, originID)
	return append([]*Conversation{origin}, children...), err
}

// LoadPeers 读取和流程里的会话同一组的其他会话。
func (s *ConversationService) LoadPeers(c *domain.Ctx) error {
	current, err := ConversationOf(c)
	if err != nil {
		return err
	}
	c.Chat.Peers = nil
	group, err := s.Group(c, c.User.ID, current.GroupID())
	if fault.Is(err, fault.KindNotFound) { // 来源会话刚刚删除
		return nil
	}
	for _, one := range group {
		if one.ID() != current.ID() {
			c.Chat.Peers = append(c.Chat.Peers, domain.Peer{ID: one.ID(), Title: one.Title(), Lead: !one.Dispatched()})
		}
	}
	return err
}

// automatic 判断消息是不是由其他会话的智能体发来，而不是用户写的。
func (m *Message) automatic() bool {
	return slices.Contains([]string{SourceLead, SourcePeer, SourceResult}, m.Source())
}

// senderInfo 是保存在消息里的发送信息，用来找到要把结果送回哪里。
func senderInfo(from *Conversation, run domain.Run, notifyOnly bool, now clock.Seconds) map[string]any {
	return map[string]any{"conversation_id": from.ID(), "title": from.Title(), "agent_id": run.LeadAgentID(), "run_id": run.ID(),
		"notify_only": notifyOnly, "sent_at": float64(now)}
}

// PeerDraft 返回当前会话的智能体发给同组会话的消息。主智能体交代的任务保持原文，其他的在第一行说明是谁发来的。
func (s *MessageService) PeerDraft(c *domain.Ctx, from, to *Conversation, id, text string, notifyOnly bool) MessageDraft {
	source := SourceLead
	if from.Dispatched() {
		source = SourcePeer
		note := "这一轮的最终回复会自动送回给对方"
		if notifyOnly {
			note = "只是通知，不需要答复"
		}
		text = fmt.Sprintf("【子会话消息】%s（conversation_id: %s），%s\n%s", from.Title(), from.ID(), note, text)
	}
	return MessageDraft{ConversationID: to.ID(), Parts: []Part{{Type: PartText, Text: text}}, ClientID: id, Source: source,
		Extra: map[string]any{"sender": senderInfo(from, c.Task.Run, notifyOnly, s.deps.now())}}
}

// Asker 是等待当前任务结果的会话，Requests 是它发来的消息。
type Asker struct {
	ConversationID string
	Requests       []string
}

// Askers 返回当前任务的结果要送给哪些会话。用户自己发起的任务没有。
//
// 任务读到的是答复时，继续的是提问之前的工作，所以要送给当时交代这项工作的会话。例如子会话收到任务后向其他会话提问，
// 得到答复再继续完成，结果仍然送给主智能体。每次只往更早的消息找，所以一定会结束。
func (s *MessageService) Askers(c *domain.Ctx) ([]Asker, error) {
	if c.Task.Run == nil {
		return nil, domain.Missing("Task.Run")
	}
	messages, err := s.ListByRun(c, c.Task.Run.ID())
	if err != nil {
		return nil, err
	}
	if c.Task.Run.Status() == interfaces.RunFinished {
		// 还在排队的消息由下一轮处理。任务失败时没有下一轮，所以也要告诉对方。
		messages = slices.DeleteFunc(messages, (*Message).Queued)
	}
	found := &askers{seen: map[string]bool{}}
	err = s.collectAskers(c, messages, found)
	return found.items, err
}

type askers struct {
	items []Asker
	seen  map[string]bool
}

func (a *askers) add(conversationID, messageID string) {
	at := slices.IndexFunc(a.items, func(one Asker) bool { return one.ConversationID == conversationID })
	if at < 0 {
		a.items, at = append(a.items, Asker{ConversationID: conversationID}), len(a.items)
	}
	a.items[at].Requests = append(a.items[at].Requests, messageID)
}

func (s *MessageService) collectAskers(ctx context.Context, messages []*Message, found *askers) error {
	for _, message := range messages {
		if found.seen[message.ID()] {
			continue
		}
		found.seen[message.ID()] = true
		switch message.Source() {
		case SourceLead, SourcePeer:
			sender, _ := message.Metadata()["sender"].(map[string]any)
			if only, _ := sender["notify_only"].(bool); only {
				continue
			}
			// 升级之前主智能体发出的消息只记录了来源会话。
			if id := TextOf(sender, "conversation_id") + TextOf(message.Metadata(), "origin_conversation_id"); id != "" {
				found.add(id, message.ID())
			}
		case SourceResult:
			if err := s.followAnswer(ctx, message, found); err != nil {
				return err
			}
		}
	}
	return nil
}

// followAnswer 找到答复对应的提问，再找提问之前是谁交代的工作。
func (s *MessageService) followAnswer(ctx context.Context, answer *Message, found *askers) error {
	result, _ := answer.Metadata()["result"].(map[string]any)
	for _, id := range textsOf(result, "requests") {
		request, err := s.Find(ctx, id)
		if err != nil {
			return err
		}
		if request == nil { // 重新生成时已经删除
			continue
		}
		sender, _ := request.Metadata()["sender"].(map[string]any)
		messages, err := s.ListByRun(ctx, TextOf(sender, "run_id"))
		if err != nil {
			return err
		}
		sentAt, _ := sender["sent_at"].(float64)
		earlier := slices.DeleteFunc(messages, func(one *Message) bool { return float64(one.data.CreatedAt) >= sentAt })
		if err := s.collectAskers(ctx, earlier, found); err != nil {
			return err
		}
	}
	return nil
}

func textsOf(data map[string]any, key string) []string {
	if values, ok := data[key].([]string); ok {
		return values
	}
	var texts []string
	values, _ := data[key].([]any) // 从数据库读出的类型
	for _, value := range values {
		if text, ok := value.(string); ok {
			texts = append(texts, text)
		}
	}
	return texts
}

// ResultDraft 返回送给 to 的结果。failure 不为空表示任务失败。
func (s *MessageService) ResultDraft(c *domain.Ctx, from *Conversation, to Asker, status, failure string) (MessageDraft, error) {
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
	title := "子会话结果"
	if !from.Dispatched() {
		title = "主智能体的答复"
	}
	return MessageDraft{ConversationID: to.ConversationID, ClientID: ident.Derive("conversation-result", runID, to.ConversationID),
		Source: SourceResult,
		Parts:  []Part{{Type: PartText, Text: fmt.Sprintf("【%s】%s（conversation_id: %s）\n%s", title, from.Title(), from.ID(), text)}},
		Extra: map[string]any{"result": map[string]any{"conversation_id": from.ID(), "title": from.Title(), "lead": !from.Dispatched(),
			"agent_id": c.Task.Run.LeadAgentID(), "run_id": runID, "status": status, "requests": to.Requests}}}, nil
}

// Exhausted 判断会话是不是已经连续收到很多条智能体发来的消息，而用户一直没有在这一组的任何一个会话里发消息。
func (s *MessageService) Exhausted(ctx context.Context, conversationID string, group []*Conversation) (bool, error) {
	streak, since, err := s.streak(ctx, conversationID)
	if err != nil || streak < maxAutomatic {
		return false, err
	}
	for _, one := range group {
		messages, err := s.window(ctx, one.ID())
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(messages, func(m *Message) bool {
			return m.data.SenderType == SenderUser && !m.automatic() && m.data.CreatedAt > since
		}) {
			return false, nil
		}
	}
	return true, nil
}

// streak 返回会话最近连续收到多少条智能体发来的消息，最多数到上限，以及其中最早一条的时间。
func (s *MessageService) streak(ctx context.Context, conversationID string) (count int, since clock.Seconds, err error) {
	messages, err := s.window(ctx, conversationID)
	for _, message := range slices.Backward(messages) {
		if message.data.SenderType != SenderUser {
			continue
		}
		if count == maxAutomatic || !message.automatic() {
			break
		}
		count, since = count+1, message.data.CreatedAt
	}
	return count, since, err
}

func (s *MessageService) window(ctx context.Context, conversationID string) ([]*Message, error) {
	records, _, err := s.deps.Messages.ListWindow(ctx, conversationID, "", MaxWindow)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	return s.restoreAll(records), nil
}

// sender 返回发送方的说明，供智能体区分是谁发的。
func (m *Message) sender() string {
	from, _ := m.Metadata()["sender"].(map[string]any)
	switch {
	case m.data.SenderType == SenderAgent:
		return "智能体 " + strings.TrimSpace(m.data.SenderID)
	case m.Source() == SourceLead:
		return "主智能体"
	case m.Source() == SourcePeer:
		return "子会话 " + TextOf(from, "title")
	case m.Source() == SourceResult:
		return "其他会话的答复"
	default:
		return "用户"
	}
}
