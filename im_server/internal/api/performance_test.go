package api

import (
	"context"
	"log/slog"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"agenthub/internal/shared/fault"
)

type stubPerformance struct {
	userID, period string
	offset, calls  int
	err            error
}

func (s *stubPerformance) GetModelPerformance(_ context.Context, userID, period string, offset int) (map[string]any, error) {
	s.userID, s.period, s.offset = userID, period, offset
	s.calls++
	return map[string]any{"range": period}, s.err
}

func TestModelPerformance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &stubPerformance{}
	router := NewRouter(Deps{Auth: stubAuth{}, Performance: service, Logger: slog.New(slog.DiscardHandler)})
	get := func(query string) (int, string) {
		rec := call(router, http.MethodGet, "/api/im/model-performance"+query, "Bearer good", "")
		return rec.Code, rec.Body.String()
	}

	// 用户编号只取自登录信息，请求里带的不起作用。
	code, body := get("?range=7d&utc_offset=-300&user_id=other")
	assert.Equal(t, http.StatusOK, code)
	assert.JSONEq(t, `{"item":{"range":"7d"}}`, body)
	assert.Equal(t, stubPerformance{userID: "u1", period: "7d", offset: -300, calls: 1}, *service)

	code, _ = get("")
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "24h", service.period)

	for _, query := range []string{"?range=1y", "?range=", "?utc_offset=x", "?utc_offset=900"} {
		code, _ = get(query)
		assert.Equal(t, http.StatusUnprocessableEntity, code, query)
	}
	assert.Equal(t, 2, service.calls)

	service.err = fault.New(fault.KindUnavailable, "智能体服务不可用")
	code, _ = get("?range=30d")
	assert.Equal(t, http.StatusServiceUnavailable, code)
}
