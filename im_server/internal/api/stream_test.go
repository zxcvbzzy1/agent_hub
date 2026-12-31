package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain"
	"agenthub/internal/domain/asset"
	"agenthub/internal/domain/notification"
	"agenthub/internal/domain/task"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

type stubEvents struct {
	Flows
	frames []notification.Frame
	cursor string
	err    error
}

func (s *stubEvents) Subscribe(ctx context.Context, _, _, cursor string) (iter.Seq2[notification.Frame, error], error) {
	s.cursor = cursor
	return func(yield func(notification.Frame, error) bool) {
		for _, frame := range s.frames {
			if !yield(frame, nil) {
				return
			}
		}
		<-ctx.Done()
	}, s.err
}

func newServer(t *testing.T, deps Deps) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	deps.Auth, deps.Logger = stubAuth{}, slog.New(slog.DiscardHandler)
	server := httptest.NewServer(NewRouter(deps))
	t.Cleanup(server.Close)
	return server
}

func send(t *testing.T, server *httptest.Server, method, path string, body io.Reader, headers map[string]string) *http.Response {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, body)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer good")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func TestConversationStreamFormat(t *testing.T) {
	events := &stubEvents{frames: []notification.Frame{
		{Kind: notification.FrameReset}, {Kind: notification.FrameEvent, Name: "message.created", Body: json.RawMessage(`{"a":1}`)},
		{Kind: notification.FrameReady, Cursor: "g/1-0"},
		{Kind: notification.FrameEvent, Name: "run.created", Cursor: "g/2-0", Body: json.RawMessage(`{"b":2}`)}}}
	closing := make(chan struct{})
	server := newServer(t, Deps{Flows: events, Closing: closing})
	response := send(t, server, http.MethodGet, "/api/im/conversations/c/events", nil, map[string]string{"Last-Event-ID": "g/0-1"})
	assert.Equal(t, "text/event-stream; charset=utf-8", response.Header.Get("Content-Type"))
	reader := bufio.NewReader(response.Body)
	want := "event: stream.reset\ndata: {}\n\nevent: message.created\ndata: {\"a\":1}\n\n" +
		"id: g/1-0\nevent: stream.ready\ndata: {}\n\nid: g/2-0\nevent: run.created\ndata: {\"b\":2}\n\n"
	got := make([]byte, len(want))
	_, err := io.ReadFull(reader, got)
	require.NoError(t, err)
	assert.Equal(t, want, string(got))
	assert.Equal(t, "g/0-1", events.cursor)
	// 服务停止时连接立即结束。
	close(closing)
	_, err = reader.ReadByte()
	assert.ErrorIs(t, err, io.EOF)
}

func TestStreamErrorsUseStatusCodes(t *testing.T) {
	server := newServer(t, Deps{Flows: &stubEvents{err: fault.NotFound("会话不存在")}})
	response := send(t, server, http.MethodGet, "/api/im/conversations/c/events", nil, nil)
	assert.Equal(t, http.StatusNotFound, response.StatusCode)
}

type stubRuns struct {
	TaskService
	agentID string
}

func (s *stubRuns) Events(_ context.Context, _, _, agentID string) ([]domain.RunEvent, error) {
	s.agentID = agentID
	return nil, nil
}

func (s *stubRuns) Watch(context.Context, string, string, string, string) (iter.Seq2[task.StreamItem, error], error) {
	return func(yield func(task.StreamItem, error) bool) {
		if yield(task.StreamItem{Kind: task.StreamEvent, Cursor: "1", Event: interfaces.RunEvent{ID: "e", Name: "tool.called"}}, nil) {
			yield(task.StreamItem{}, errors.New("断开"))
		}
	}, nil
}

func TestRunEventsListOrStream(t *testing.T) {
	runs := &stubRuns{}
	server := newServer(t, Deps{Tasks: runs})
	list := send(t, server, http.MethodGet, "/api/im/runs/r/events?agent_id=a", nil, nil)
	raw, err := io.ReadAll(list.Body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"items":[]}`, string(raw))
	assert.Equal(t, "a", runs.agentID)

	stream := send(t, server, http.MethodGet, "/api/im/runs/r/events", nil, map[string]string{"Accept": "text/event-stream"})
	raw, err = io.ReadAll(stream.Body)
	require.NoError(t, err, "出错时正常结束，由浏览器重新连接")
	assert.True(t, strings.HasPrefix(string(raw), "id: 1\nevent: tool.called\ndata: {\"event_id\":\"e\""))
}

type stubFiles struct {
	FileService
	name, mimeType, content string
	err                     error
}

func (s *stubFiles) Upload(_ context.Context, _, name, mimeType string, content io.Reader) (*asset.File, error) {
	raw, err := io.ReadAll(content)
	s.name, s.mimeType, s.content = name, mimeType, string(raw)
	return &asset.File{}, errors.Join(err, s.err)
}

func TestUploadFile(t *testing.T) {
	files := &stubFiles{}
	server := newServer(t, Deps{Files: files})
	body := &strings.Builder{}
	form := multipart.NewWriter(body)
	require.NoError(t, form.WriteField("other", "x"))
	part, err := form.CreateFormFile("file", "说明.txt")
	require.NoError(t, err)
	_, err = io.WriteString(part, "内容")
	require.NoError(t, err)
	require.NoError(t, form.Close())
	headers := map[string]string{"Content-Type": form.FormDataContentType()}
	response := send(t, server, http.MethodPost, "/api/im/files/upload", strings.NewReader(body.String()), headers)
	assert.Equal(t, http.StatusCreated, response.StatusCode)
	assert.Equal(t, []string{"说明.txt", "application/octet-stream", "内容"}, []string{files.name, files.mimeType, files.content})

	response = send(t, server, http.MethodPost, "/api/im/files/upload", strings.NewReader("{}"), nil)
	assert.Equal(t, http.StatusUnprocessableEntity, response.StatusCode)
	files.err = fault.New(fault.KindTooLarge, "文件不能超过 100 MiB")
	response = send(t, server, http.MethodPost, "/api/im/files/upload", strings.NewReader(body.String()), headers)
	assert.Equal(t, http.StatusRequestEntityTooLarge, response.StatusCode)
}

func TestFaultStatus(t *testing.T) {
	cases := map[int]error{
		400: fault.Invalid("x"), 404: fault.NotFound("x"), 409: fault.Conflict("x"), 410: fault.New(fault.KindGone, "x"),
		503: fault.Wrap(fault.KindUnavailable, "x", errors.New("dial 10.0.0.1")), 504: fault.New(fault.KindTimeout, "x"),
	}
	for status, cause := range cases {
		server := newServer(t, Deps{Flows: &stubEvents{err: cause}})
		response := send(t, server, http.MethodGet, "/api/im/conversations/c/events", nil, nil)
		raw, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		assert.Equal(t, status, response.StatusCode)
		assert.JSONEq(t, `{"detail":"x"}`, string(raw), "不返回内部细节")
	}
}

func TestHeartbeatClosesRevokedLogin(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	c.Set(tokenKey, "revoked")
	h := handler{deps: Deps{Auth: stubAuth{}, HeartbeatEvery: time.Millisecond}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.stream(c, func(func(sseFrame, error) bool) { <-c.Request.Context().Done() })
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("退出登录后连接应当结束")
	}
}
