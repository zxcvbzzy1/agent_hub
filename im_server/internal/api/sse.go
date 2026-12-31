package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain"
	"agenthub/internal/domain/identity"
	"agenthub/internal/domain/notification"
	"agenthub/internal/domain/task"
)

const heartbeat = 15 * time.Second

// 控制帧的名称。reset 表示清空后重新接收历史，ready 表示历史已经发完。
const (
	streamReset      = "stream.reset"
	streamReady      = "stream.ready"
	streamCheckpoint = "stream.checkpoint"
)

var emptyData = json.RawMessage("{}")

type sseFrame struct {
	id, name string
	data     json.RawMessage
}

type sseResult struct {
	frame sseFrame
	err   error
}

// stream 把帧写成 SSE。没有新内容时定时发送心跳，并检查登录是否仍然有效。
func (h handler) stream(c *gin.Context, frames iter.Seq2[sseFrame, error]) {
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	results := make(chan sseResult)
	go func() {
		defer close(results)
		for frame, err := range frames {
			select {
			case results <- sseResult{frame, err}:
			case <-ctx.Done():
				return
			}
		}
	}()
	header := c.Writer.Header()
	header.Set("Content-Type", "text/event-stream; charset=utf-8")
	header.Set("Cache-Control", "no-cache, no-store")
	header.Set("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	c.Writer.Flush()
	ticker := time.NewTicker(cmp.Or(h.deps.HeartbeatEvery, heartbeat))
	defer ticker.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-h.deps.Closing:
			return
		case <-ticker.C:
			if _, authErr := h.deps.Auth.Authenticate(ctx, currentToken(c)); errors.Is(authErr, identity.ErrSessionInvalid) {
				return
			}
			_, err = io.WriteString(c.Writer, ": ping\n\n")
		case result, open := <-results:
			if !open {
				return
			}
			if result.err != nil {
				h.errs.logger.WarnContext(ctx, "event stream interrupted", "path", c.FullPath(), "error", result.err)
				return
			}
			err = writeFrame(c.Writer, result.frame)
		}
		if err != nil {
			return
		}
		c.Writer.Flush()
	}
}

func writeFrame(w io.Writer, frame sseFrame) error {
	var buffer bytes.Buffer
	if frame.id != "" {
		fmt.Fprintf(&buffer, "id: %s\n", frame.id)
	}
	// data 是一行 JSON，换行已经被转义。
	fmt.Fprintf(&buffer, "event: %s\ndata: %s\n\n", frame.name, frame.data)
	_, err := w.Write(buffer.Bytes())
	return err //nolint:wrapcheck // 只用来判断连接是否断开
}

func wantsStream(c *gin.Context) bool {
	return strings.Contains(c.GetHeader("Accept"), "text/event-stream")
}

func conversationFrames(frames iter.Seq2[notification.Frame, error]) iter.Seq2[sseFrame, error] {
	names := map[notification.FrameKind]string{
		notification.FrameReset: streamReset, notification.FrameReady: streamReady, notification.FrameCheckpoint: streamCheckpoint}
	return func(yield func(sseFrame, error) bool) {
		for item, err := range frames {
			frame := sseFrame{id: item.Cursor, name: item.Name, data: item.Body}
			if name := names[item.Kind]; name != "" {
				frame.name, frame.data = name, emptyData
			}
			if !yield(frame, err) {
				return
			}
		}
	}
}

func runFrames(items iter.Seq2[task.StreamItem, error]) iter.Seq2[sseFrame, error] {
	names := map[task.StreamKind]string{
		task.StreamReset: streamReset, task.StreamReady: streamReady, task.StreamCheckpoint: streamCheckpoint}
	return func(yield func(sseFrame, error) bool) {
		for item, err := range items {
			frame := sseFrame{id: item.Cursor, name: names[item.Kind], data: emptyData}
			if item.Kind == task.StreamEvent && err == nil {
				frame.name = item.Event.Name
				frame.data, err = json.Marshal(domain.RunEvent(item.Event))
			}
			if !yield(frame, err) {
				return
			}
		}
	}
}
