package task

import (
	"context"
	"encoding/json"
	"fmt"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

// 这里是主智能体派发子会话、以及同一组会话互相发消息和查看进展的请求。智能体在 agent_flow 里登记请求并等待，由 im_server 处理后回复，不需要用户确认。

// EventDispatch 是智能体登记派发请求的事件；KindConversation 是请求在确认记录里的类型。
const (
	EventDispatch    = "conversation.requested"
	KindConversation = "conversation"
)

// 派发请求的操作。
const (
	DispatchCreate = "create"
	DispatchSend   = "send"
	DispatchRead   = "read"
)

// MaxRunningChildren 是一个会话最多同时运行的子会话数量。
const MaxRunningChildren = 5

const dispatchRetry = "暂时无法处理，请稍后重试"

// DispatchRequest 是一个派发请求，字段与 agent_flow 的 application/tooling/builtin/conversations.py 一致。
type DispatchRequest struct {
	ItemID         string `json:"-"`
	Operation      string `json:"operation"`
	Title          string `json:"title"`
	LeadAgentID    string `json:"lead_agent_id"`
	Mode           string `json:"mode"`
	Message        string `json:"message"`
	ConversationID string `json:"conversation_id"`
	NotifyOnly     bool   `json:"notify_only"` // 发出的消息只是通知，不需要对方答复
	Count          int    `json:"count"`
	MessageID      string `json:"message_id"`
	Offset         int    `json:"offset"`
}

// NewID 返回要创建的内容的编号。同一个请求得到相同的结果，重试时不会重复创建。
func (r *DispatchRequest) NewID(kind string) string { return ident.Derive("dispatch-"+kind, r.ItemID) }

// DispatchRequest 读取当前事件里的派发请求。不是派发请求，或者已经处理过时返回 nil。
func (s *Service) DispatchRequest(c *domain.Ctx) (*DispatchRequest, error) {
	e := runEvent(c.Task.Event)
	if e.Name != EventDispatch {
		return nil, nil
	}
	items, err := s.deps.Confirmations.ListConfirmations(c, c.Task.Run.ID())
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return nil, fmt.Errorf("list dispatch requests: %w", err)
	}
	id := e.text("confirmation_id")
	for _, item := range items {
		if item["confirmation_id"] != id {
			continue
		}
		request := DispatchRequest{ItemID: id}
		raw, err := json.Marshal(e.Payload["request"])
		if err == nil {
			err = json.Unmarshal(raw, &request)
		}
		return &request, wrap("parse dispatch request", err)
	}
	return nil, nil
}

// ReplyDispatch 把处理结果交给智能体。任务已经取消时不需要再回复。
func (s *Service) ReplyDispatch(c *domain.Ctx, request *DispatchRequest, result map[string]any) error {
	return s.decideDispatch(c, request, interfaces.Decision{Approved: true, Result: result})
}

// RefuseDispatch 告诉智能体请求没有完成，cause 是可以展示的原因。
func (s *Service) RefuseDispatch(c *domain.Ctx, request *DispatchRequest, cause error) error {
	reason := fault.MessageOf(cause)
	if reason == "" {
		reason = dispatchRetry
	}
	return s.decideDispatch(c, request, interfaces.Decision{Reason: reason})
}

func (s *Service) decideDispatch(c *domain.Ctx, request *DispatchRequest, decision interfaces.Decision) error {
	_, err := s.deps.Confirmations.ResolveConfirmation(c, c.Task.Run.ID(), request.ItemID, decision)
	if err != nil && !fault.Is(err, fault.KindNotFound) {
		return fmt.Errorf("reply dispatch request: %w", err)
	}
	return nil
}

// StatusVisible 判断当前事件有没有改变任务的状态，或者是否在等待用户处理。
func (s *Service) StatusVisible(c *domain.Ctx) bool {
	return c.Task.StatusChanged || c.Task.Changed && runEvent(c.Task.Event).confirmation()
}

// Cancelled 判断流程里的任务是不是被用户取消。
func (s *Service) Cancelled(c *domain.Ctx) bool {
	return c.Task.Run.Status() == interfaces.RunCancelled
}

// ActiveByConversation 返回用户进行中的任务，按会话编号索引。
func (s *Service) ActiveByConversation(ctx context.Context, userID string) (map[string]*Run, error) {
	records, err := s.deps.Runs.ListByOwner(ctx, userID, true, listLimit)
	if err != nil {
		return nil, fmt.Errorf("list active runs: %w", err)
	}
	active := make(map[string]*Run, len(records))
	for _, run := range restoreAll(records) {
		active[run.ConversationID()] = run
	}
	return active, nil
}

// peers 返回同一组里的其他会话，写进主智能体的上下文。
func (s *Service) peers(c *domain.Ctx) ([]interfaces.PeerConversation, error) {
	if len(c.Chat.Peers) == 0 {
		return nil, nil
	}
	active, err := s.ActiveByConversation(c, c.Task.Run.OwnerID())
	if err != nil {
		return nil, err
	}
	items := make([]interfaces.PeerConversation, 0, len(c.Chat.Peers))
	for _, peer := range c.Chat.Peers {
		items = append(items, interfaces.PeerConversation{ID: peer.ID, Title: peer.Title, Lead: peer.Lead, Running: active[peer.ID] != nil})
	}
	return items, nil
}

// Interrupted 判断会话最近一次任务是不是被用户停止。
func (s *Service) Interrupted(ctx context.Context, conversationID string) (bool, error) {
	records, err := s.deps.Runs.ListByConversation(ctx, conversationID, 1)
	if err != nil {
		return false, fmt.Errorf("get latest run: %w", err)
	}
	return len(records) > 0 && (records[0].CancelRequested || records[0].Status == interfaces.RunCancelled), nil
}
