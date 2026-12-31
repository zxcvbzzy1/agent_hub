package agentflow

import (
	"context"
	"errors"
	"io"
	"iter"

	pb "agenthub/gen/agentflow/v1"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

var statuses = map[pb.RunStatus]string{
	pb.RunStatus_RUN_STATUS_PENDING: interfaces.RunPending, pb.RunStatus_RUN_STATUS_RUNNING: interfaces.RunRunning,
	pb.RunStatus_RUN_STATUS_FINISHED: interfaces.RunFinished, pb.RunStatus_RUN_STATUS_FAILED: interfaces.RunFailed,
	pb.RunStatus_RUN_STATUS_CANCELLED: interfaces.RunCancelled,
}

// modes 是 agent_flow 支持的执行方式。增加执行方式的插件时，这里和协议也要加上。
var modes = map[string]pb.RunMode{"react": pb.RunMode_RUN_MODE_REACT, "plan": pb.RunMode_RUN_MODE_PLAN}

// StartRun 启动运行。相同的 run_id 只执行一次。
func (c *Client) StartRun(ctx context.Context, request interfaces.StartRequest) error {
	task := request.Run
	mode, known := modes[task.Mode]
	if !known {
		return fault.Invalid("智能体服务不支持这种执行方式: " + task.Mode)
	}
	message := &pb.StartRunRequest{
		RunId: task.ID, Mode: mode, Prompt: request.Prompt, UserQuestion: request.UserQuestion,
		LeadAgentId: task.LeadAgentID, AvailableAgentIds: task.AvailableAgents, RequiredAgentIds: task.RequiredAgents,
		PinnedContext: request.PinnedContext, InputFiles: inputFiles(request.Files),
		Options: &pb.RunOptions{OwnerId: task.OwnerID, WorkspaceId: task.WorkspaceID, MemoryWrite: task.MemoryWrite,
			Knowledge: knowledgeScope(task.Knowledge), AllowDispatch: request.AllowDispatch},
		MemoryScope: &pb.MemoryScope{UserId: task.OwnerID, ConversationId: task.ConversationID},
	}
	for _, item := range request.History {
		message.History = append(message.History, &pb.HistoryMessage{Role: item.Role, Content: item.Content})
	}
	for _, item := range request.Peers {
		message.PeerConversations = append(message.PeerConversations,
			&pb.PeerConversation{ConversationId: item.ID, Title: item.Title, Running: item.Running, Lead: item.Lead})
	}
	_, err := c.runs.StartRun(ctx, message)
	return err
}

func inputFiles(files []interfaces.InputFile) []*pb.InputFile {
	items := make([]*pb.InputFile, 0, len(files))
	for _, item := range files {
		items = append(items, &pb.InputFile{FileId: item.FileID, Sha256: item.SHA256})
	}
	return items
}

// GetRun 返回运行的当前结果。
func (c *Client) GetRun(ctx context.Context, runID string) (interfaces.RunSnapshot, error) {
	response, err := c.runs.GetRun(ctx, &pb.GetRunRequest{RunId: runID})
	if err != nil {
		return interfaces.RunSnapshot{}, err
	}
	item := response.GetRun()
	return interfaces.RunSnapshot{
		Status: statuses[item.GetStatus()], Final: item.GetFinal(), Error: item.GetError(), ErrorCode: item.GetErrorCode(),
		CancelRequested: item.GetCancelRequested(), Plan: object(item.GetPlan()), Health: object(item.GetExecutionHealth()),
		StartedAt: seconds(item.GetStartedAt()), FinishedAt: seconds(item.GetFinishedAt()),
	}, nil
}

// CancelRun 取消运行，已经结束时不报错。
func (c *Client) CancelRun(ctx context.Context, runID string) error {
	_, err := c.runs.CancelRun(ctx, &pb.CancelRunRequest{RunId: runID})
	return err
}

// DeleteRun 停止并删除运行，以及它产生的事件和记忆。
func (c *Client) DeleteRun(ctx context.Context, runID string) error {
	_, err := c.runs.DeleteRun(ctx, &pb.DeleteRunRequest{RunId: runID})
	return err
}

// SendRunMessage 把用户的消息交给运行。运行已经结束时不报错，消息留在队列里。
func (c *Client) SendRunMessage(ctx context.Context, runID string, message interfaces.RunMessage) error {
	_, err := c.runs.SendRunMessage(ctx, &pb.SendRunMessageRequest{RunId: runID, MessageId: message.ID, Text: message.Text,
		Source: message.Source, InputFiles: inputFiles(message.Files)})
	return err
}

// WithdrawRunMessage 撤回还没有读到的消息，返回 false 表示智能体已经读到。
func (c *Client) WithdrawRunMessage(ctx context.Context, runID, messageID string) (bool, error) {
	response, err := c.runs.WithdrawRunMessage(ctx, &pb.WithdrawRunMessageRequest{RunId: runID, MessageId: messageID})
	return response.GetStatus() != pb.RunMessageStatus_RUN_MESSAGE_STATUS_DELIVERED, err
}

// WatchRun 先返回历史，再返回实时事件，运行结束后停止。
func (c *Client) WatchRun(ctx context.Context, runID, cursor, agentID string) iter.Seq2[interfaces.StreamItem, error] {
	return func(yield func(interfaces.StreamItem, error) bool) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		stream, err := c.runs.WatchRun(ctx, &pb.WatchRunRequest{RunId: runID, Cursor: cursor, AgentId: agentID})
		if err != nil {
			yield(interfaces.StreamItem{}, translate(err))
			return
		}
		for {
			response, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(interfaces.StreamItem{}, translate(err))
				return
			}
			if !yield(streamItem(runID, response), nil) {
				return
			}
		}
	}
}

func streamItem(runID string, response *pb.WatchRunResponse) interfaces.StreamItem {
	item := interfaces.StreamItem{Kind: interfaces.StreamCheckpoint, Cursor: response.GetCursor()}
	switch {
	case response.GetEvent() != nil:
		item.Kind, item.Event = interfaces.StreamEvent, runEvent(runID, response.GetEvent())
	case response.GetReset_() != nil:
		item.Kind = interfaces.StreamReset
	case response.GetReady() != nil:
		item.Kind = interfaces.StreamReady
	}
	return item
}

func runEvent(runID string, item *pb.RunEvent) interfaces.RunEvent {
	return interfaces.RunEvent{ID: item.GetEventId(), RunID: runID, Name: item.GetName(), AgentID: item.GetAgentId(),
		ExecutionID: item.GetExecutionId(), Payload: object(item.GetPayload()), CreatedAt: seconds(item.GetCreatedAt())}
}

// ListRunEvents 返回运行保存下来的全部事件。
func (c *Client) ListRunEvents(ctx context.Context, runID string) ([]interfaces.RunEvent, error) {
	response, err := c.runs.ListRunEvents(ctx, &pb.ListRunEventsRequest{RunId: runID})
	if err != nil {
		return nil, err
	}
	events := make([]interfaces.RunEvent, 0, len(response.GetEvents()))
	for _, item := range response.GetEvents() {
		events = append(events, runEvent(runID, item))
	}
	return events, nil
}

// GetContextUsage 返回每个智能体的上下文用量。
func (c *Client) GetContextUsage(ctx context.Context, runID string) ([]map[string]any, error) {
	response, err := c.runs.GetContextUsage(ctx, &pb.GetContextUsageRequest{RunId: runID})
	if err != nil {
		return nil, err
	}
	return objects(response.GetItems()), nil
}

// GetContextSnapshot 返回智能体最近一次发给模型的内容。
func (c *Client) GetContextSnapshot(ctx context.Context, runID, agentID string) (map[string]any, error) {
	response, err := c.runs.GetContextSnapshot(ctx, &pb.GetContextSnapshotRequest{RunId: runID, AgentId: agentID})
	if err != nil {
		return nil, err
	}
	return object(response.GetItem()), nil
}

// ListConfirmations 返回等待处理的审批和提问。
func (c *Client) ListConfirmations(ctx context.Context, runID string) ([]map[string]any, error) {
	response, err := c.runs.ListConfirmations(ctx, &pb.ListConfirmationsRequest{RunId: runID})
	if err != nil {
		return nil, err
	}
	return objects(response.GetItems()), nil
}

// ResolveConfirmation 允许或拒绝一次工具调用，或者提交创建的结果。
func (c *Client) ResolveConfirmation(ctx context.Context, runID, confirmationID string, decision interfaces.Decision) (map[string]any, error) {
	result, err := toStruct(decision.Result)
	if err != nil {
		return nil, err
	}
	response, err := c.runs.ResolveConfirmation(ctx, &pb.ResolveConfirmationRequest{RunId: runID, ConfirmationId: confirmationID,
		Approved: decision.Approved, Reason: decision.Reason, Result: result})
	if err != nil {
		return nil, err
	}
	return object(response.GetItem()), nil
}

// AnswerQuestion 提交用户的回答。
func (c *Client) AnswerQuestion(ctx context.Context, runID, questionID string, answers []interfaces.QuestionReply, files []interfaces.InputFile) (map[string]any, error) {
	request := &pb.AnswerQuestionRequest{RunId: runID, ConfirmationId: questionID, Attachments: inputFiles(files)}
	for _, item := range answers {
		request.Answers = append(request.Answers, &pb.QuestionAnswer{
			QuestionId: item.QuestionID, SelectedOptionIds: item.Selected, Text: item.Text})
	}
	response, err := c.runs.AnswerQuestion(ctx, request)
	if err != nil {
		return nil, err
	}
	return object(response.GetItem()), nil
}

var ratings = map[string]pb.RunRating{"good": pb.RunRating_RUN_RATING_GOOD, "bad": pb.RunRating_RUN_RATING_BAD}

// RateRun 保存对结果的评价，空表示取消。
func (c *Client) RateRun(ctx context.Context, runID, ownerID, rating string) error {
	_, err := c.runs.RateRun(ctx, &pb.RateRunRequest{RunId: runID, OwnerId: ownerID, Rating: ratings[rating]})
	return err
}
