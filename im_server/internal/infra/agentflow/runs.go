package agentflow

import (
	"context"
	"errors"
	"io"
	"iter"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/legacy/domain/run"
)

var statuses = map[pb.RunStatus]run.Status{
	pb.RunStatus_RUN_STATUS_PENDING: run.StatusPending, pb.RunStatus_RUN_STATUS_RUNNING: run.StatusRunning,
	pb.RunStatus_RUN_STATUS_FINISHED: run.StatusFinished, pb.RunStatus_RUN_STATUS_FAILED: run.StatusFailed,
	pb.RunStatus_RUN_STATUS_CANCELLED: run.StatusCancelled,
}

// StartRun 启动运行。相同的 run_id 只执行一次。
func (c *Client) StartRun(ctx context.Context, request run.StartRequest) error {
	task := request.Run
	mode := pb.RunMode_RUN_MODE_REACT
	if task.Mode == run.ModePlan {
		mode = pb.RunMode_RUN_MODE_PLAN
	}
	message := &pb.StartRunRequest{
		RunId: task.ID, Mode: mode, Prompt: request.Prompt, UserQuestion: request.UserQuestion,
		LeadAgentId: task.LeadAgentID, AvailableAgentIds: task.AvailableAgents, RequiredAgentIds: task.RequiredAgents,
		PinnedContext: request.PinnedContext, InputFiles: inputFiles(request.Files),
		Options:     &pb.RunOptions{OwnerId: task.OwnerID, WorkspaceId: task.WorkspaceID, MemoryWrite: task.MemoryWrite},
		MemoryScope: &pb.MemoryScope{UserId: task.OwnerID, ConversationId: task.ConversationID},
	}
	for _, item := range request.History {
		message.History = append(message.History, &pb.HistoryMessage{Role: item.Role, Content: item.Content})
	}
	_, err := c.runs.StartRun(ctx, message)
	return err
}

func inputFiles(files []run.InputFile) []*pb.InputFile {
	items := make([]*pb.InputFile, 0, len(files))
	for _, item := range files {
		items = append(items, &pb.InputFile{FileId: item.FileID, Sha256: item.SHA256})
	}
	return items
}

// GetRun 返回运行的当前结果。
func (c *Client) GetRun(ctx context.Context, runID string) (run.Snapshot, error) {
	response, err := c.runs.GetRun(ctx, &pb.GetRunRequest{RunId: runID})
	if err != nil {
		return run.Snapshot{}, err
	}
	item := response.GetRun()
	return run.Snapshot{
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

// WatchRun 先返回历史，再返回实时事件，运行结束后停止。
func (c *Client) WatchRun(ctx context.Context, runID, cursor, agentID string) iter.Seq2[run.StreamItem, error] {
	return func(yield func(run.StreamItem, error) bool) {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		stream, err := c.runs.WatchRun(ctx, &pb.WatchRunRequest{RunId: runID, Cursor: cursor, AgentId: agentID})
		if err != nil {
			yield(run.StreamItem{}, translate(err))
			return
		}
		for {
			response, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				yield(run.StreamItem{}, translate(err))
				return
			}
			if !yield(streamItem(runID, response), nil) {
				return
			}
		}
	}
}

func streamItem(runID string, response *pb.WatchRunResponse) run.StreamItem {
	item := run.StreamItem{Kind: run.StreamCheckpoint, Cursor: response.GetCursor()}
	switch {
	case response.GetEvent() != nil:
		item.Kind, item.Event = run.StreamEvent, runEvent(runID, response.GetEvent())
	case response.GetReset_() != nil:
		item.Kind = run.StreamReset
	case response.GetReady() != nil:
		item.Kind = run.StreamReady
	}
	return item
}

func runEvent(runID string, item *pb.RunEvent) run.Event {
	return run.Event{ID: item.GetEventId(), RunID: runID, Name: item.GetName(), AgentID: item.GetAgentId(),
		ExecutionID: item.GetExecutionId(), Payload: object(item.GetPayload()), CreatedAt: seconds(item.GetCreatedAt())}
}

// ListRunEvents 返回运行保存下来的全部事件。
func (c *Client) ListRunEvents(ctx context.Context, runID string) ([]run.Event, error) {
	response, err := c.runs.ListRunEvents(ctx, &pb.ListRunEventsRequest{RunId: runID})
	if err != nil {
		return nil, err
	}
	events := make([]run.Event, 0, len(response.GetEvents()))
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

// ListConfirmations 返回等待处理的审批和提问。
func (c *Client) ListConfirmations(ctx context.Context, runID string) ([]map[string]any, error) {
	response, err := c.runs.ListConfirmations(ctx, &pb.ListConfirmationsRequest{RunId: runID})
	if err != nil {
		return nil, err
	}
	return objects(response.GetItems()), nil
}

// ResolveConfirmation 允许或拒绝一次工具调用。
func (c *Client) ResolveConfirmation(ctx context.Context, runID, confirmationID string, approved bool, reason string) (map[string]any, error) {
	response, err := c.runs.ResolveConfirmation(ctx, &pb.ResolveConfirmationRequest{
		RunId: runID, ConfirmationId: confirmationID, Approved: approved, Reason: reason})
	if err != nil {
		return nil, err
	}
	return object(response.GetItem()), nil
}

// AnswerQuestion 提交用户的回答。
func (c *Client) AnswerQuestion(ctx context.Context, runID, questionID string, answers []run.Answer, files []run.InputFile) (map[string]any, error) {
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
