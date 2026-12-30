package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/gin-gonic/gin"

	"agenthub/internal/legacy/domain/identity"
)

const (
	userKey  = "current_user"
	tokenKey = "current_token"
)

// requireUser 校验 Authorization: Bearer，并把当前用户放进请求上下文。
func requireUser(auth AuthService, errs errorWriter) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			c.Header("WWW-Authenticate", "Bearer")
			abort(c, http.StatusUnauthorized, "未登录")
			return
		}
		user, err := auth.Authenticate(c.Request.Context(), token)
		if err != nil {
			errs.write(c, err)
			return
		}
		c.Set(userKey, user)
		c.Set(tokenKey, token)
		c.Next()
	}
}

func bearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(header, " ")
	token = strings.TrimSpace(token)
	return token, found && strings.EqualFold(scheme, "bearer") && token != ""
}

// currentUser 只能在 requireUser 之后的处理器里调用。
func currentUser(c *gin.Context) identity.User { return c.MustGet(userKey).(identity.User) }

func currentToken(c *gin.Context) string { return c.GetString(tokenKey) }

func limitBody(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}

func recovery(logger *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, cause any) {
		logger.ErrorContext(c.Request.Context(), "handler panic",
			"path", c.FullPath(), "cause", cause, "stack", string(debug.Stack()))
		abort(c, http.StatusInternalServerError, "服务器内部错误")
	})
}
