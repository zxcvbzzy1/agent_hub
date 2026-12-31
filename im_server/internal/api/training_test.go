package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/shared/fault"
)

type stubTraining struct {
	Flows
	userID, conversationID string
	query                  task.TrainingQuery
	rating                 string
	err                    error
}

func (s *stubTraining) PreviewTrainingExport(_ context.Context, userID, conversationID string, query task.TrainingQuery) (map[string]any, error) {
	s.userID, s.conversationID, s.query = userID, conversationID, query
	return map[string]any{"rows": 1}, s.err
}

func (s *stubTraining) ExportTrainingData(_ context.Context, _, _ string, query task.TrainingQuery) (io.ReadCloser, error) {
	s.query = query
	return io.NopCloser(strings.NewReader("zip")), s.err
}

func (s *stubTraining) RateMessage(_ context.Context, _, _, rating string) (chat.MessageView, error) {
	s.rating = rating
	return chat.MessageView{}, s.err
}

func TestTrainingExport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	flows := &stubTraining{}
	router := NewRouter(Deps{Auth: stubAuth{}, Flows: flows, Logger: slog.New(slog.DiscardHandler)})
	post := func(path, body string) (int, http.Header, string) {
		rec := call(router, http.MethodPost, "/api/im/training-exports"+path, "Bearer good", body)
		return rec.Code, rec.Header(), rec.Body.String()
	}

	code, _, body := post("/preview", `{"format":"openai_sft","scope":{"conversation_id":"c","since":"2026-12-01T00:00:00+08:00","until":null},
		"include_failed":true}`)
	assert.Equal(t, http.StatusOK, code)
	assert.JSONEq(t, `{"item":{"rows":1}}`, body)
	assert.Equal(t, "u1", flows.userID)
	assert.Equal(t, "c", flows.conversationID)
	assert.True(t, flows.query.IncludeFailed && flows.query.Until.IsZero())
	assert.Equal(t, time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC), flows.query.Since.UTC())

	code, header, body := post("", `{"format":"openai_rft","scope":{"run_ids":["r"]}}`)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "zip", body)
	assert.Equal(t, "application/zip", header.Get("Content-Type"))
	assert.Contains(t, header.Get("Content-Disposition"), "openai_rft.zip")
	assert.Equal(t, []string{"r"}, flows.query.RunIDs)

	code, _, _ = post("", `{"scope":{"run_ids":["r"]}}`)
	assert.Equal(t, http.StatusUnprocessableEntity, code)
	flows.err = fault.Invalid("没有可以导出的内容")
	code, _, body = post("", `{"format":"openai_sft"}`)
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Contains(t, body, "没有可以导出的内容")
}

func TestRateMessage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	flows := &stubTraining{rating: "未调用"}
	router := NewRouter(Deps{Auth: stubAuth{}, Flows: flows, Logger: slog.New(slog.DiscardHandler)})
	rate := func(body string) int {
		return call(router, http.MethodPut, "/api/im/messages/m/rating", "Bearer good", body).Code
	}
	assert.Equal(t, http.StatusUnprocessableEntity, rate(`{}`))
	assert.Equal(t, "未调用", flows.rating)
	assert.Equal(t, http.StatusOK, rate(`{"rating":""}`), "空表示取消")
	assert.Empty(t, flows.rating)
}
