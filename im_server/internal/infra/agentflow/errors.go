package agentflow

import (
	"context"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"agenthub/internal/shared/fault"
)

const unavailable = "智能体服务暂时不可用，请稍后重试"

// translate 把 gRPC 状态转换成业务错误。没有对应类型的按内部错误处理。
func translate(err error) error {
	if err == nil {
		return nil
	}
	state, ok := status.FromError(err)
	if !ok {
		return err
	}
	switch state.Code() {
	case codes.InvalidArgument:
		return fault.Wrap(fault.KindInvalid, state.Message(), err)
	case codes.NotFound:
		return fault.Wrap(fault.KindNotFound, state.Message(), err)
	case codes.FailedPrecondition, codes.Aborted, codes.AlreadyExists:
		return fault.Wrap(fault.KindConflict, state.Message(), err)
	case codes.Unavailable:
		return fault.Wrap(fault.KindUnavailable, unavailable, err)
	case codes.DeadlineExceeded:
		return fault.Wrap(fault.KindTimeout, "智能体服务响应超时，请重试", err)
	case codes.ResourceExhausted:
		return fault.Wrap(fault.KindTooLarge, "内容超过大小上限", err)
	case codes.Canceled:
		return fmt.Errorf("agent_flow call stopped: %w", context.Canceled)
	default:
		return fmt.Errorf("agent_flow %s: %w", state.Code(), err)
	}
}
