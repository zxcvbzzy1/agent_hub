package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"agenthub/internal/legacy/domain/identity"
	"agenthub/internal/shared/fault"
)

// abort 返回与旧接口相同的错误格式。
func abort(c *gin.Context, status int, detail string) {
	c.AbortWithStatusJSON(status, gin.H{"detail": detail})
}

var faultStatus = map[fault.Kind]int{
	fault.KindInvalid: http.StatusBadRequest, fault.KindNotFound: http.StatusNotFound,
	fault.KindConflict: http.StatusConflict, fault.KindGone: http.StatusGone,
	fault.KindTooLarge: http.StatusRequestEntityTooLarge, fault.KindUnavailable: http.StatusServiceUnavailable,
	fault.KindTimeout: http.StatusGatewayTimeout,
}

type errorWriter struct{ logger *slog.Logger }

// write 把业务错误转成状态码。没有列出的错误只写日志，不把细节返回给用户。
func (w errorWriter) write(c *gin.Context, err error) {
	var invalid *identity.ValidationError
	switch {
	case errors.As(err, &invalid):
		abort(c, http.StatusBadRequest, invalid.Message)
	case errors.Is(err, identity.ErrUsernameTaken):
		abort(c, http.StatusBadRequest, identity.ErrUsernameTaken.Error())
	case errors.Is(err, identity.ErrEmailTaken):
		abort(c, http.StatusBadRequest, identity.ErrEmailTaken.Error())
	case errors.Is(err, identity.ErrInvalidCredentials):
		abort(c, http.StatusUnauthorized, identity.ErrInvalidCredentials.Error())
	case errors.Is(err, identity.ErrSessionInvalid):
		c.Header("WWW-Authenticate", "Bearer")
		abort(c, http.StatusUnauthorized, identity.ErrSessionInvalid.Error())
	case c.Request.Context().Err() != nil && errors.Is(err, context.Canceled):
		c.Abort() // 客户端已经断开，不需要响应
	case faultStatus[fault.KindOf(err)] != 0:
		status := faultStatus[fault.KindOf(err)]
		if status >= http.StatusInternalServerError {
			w.logger.WarnContext(c.Request.Context(), "dependency failed", "path", c.FullPath(), "error", err)
		}
		abort(c, status, fault.MessageOf(err))
	default:
		w.logger.ErrorContext(c.Request.Context(), "request failed", "path", c.FullPath(), "error", err)
		abort(c, http.StatusInternalServerError, "服务器内部错误")
	}
}

// bindJSON 解析请求体，失败时已经写好响应。
func bindJSON(c *gin.Context, into any) bool {
	err := c.ShouldBindJSON(into)
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		abort(c, http.StatusRequestEntityTooLarge, "请求内容过大")
		return false
	}
	abort(c, http.StatusUnprocessableEntity, "请求格式不正确")
	return false
}
