package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"
	sloggin "github.com/samber/slog-gin"
)

const maxJSONBody = 4 << 20

// Deps 是路由需要的依赖。
type Deps struct {
	Auth           AuthService
	Checks         map[string]Pinger
	Logger         *slog.Logger
	AllowedOrigins []string
}

// NewRouter 组装全部路由。只有注册、登录和健康检查不需要令牌，
// 其他路由都必须挂在 private 分组下。
func NewRouter(deps Deps) *gin.Engine {
	engine := gin.New()
	engine.HandleMethodNotAllowed = true
	engine.Use(requestid.New(), sloggin.New(deps.Logger), recovery(deps.Logger))
	if len(deps.AllowedOrigins) > 0 {
		engine.Use(cors.New(cors.Config{
			AllowOrigins:  deps.AllowedOrigins,
			AllowMethods:  []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
			AllowHeaders:  []string{"Authorization", "Content-Type", "Last-Event-ID"},
			ExposeHeaders: []string{"X-Request-ID", "Content-Disposition"},
		}))
	}
	engine.NoRoute(func(c *gin.Context) { abort(c, http.StatusNotFound, "接口不存在") })
	engine.NoMethod(func(c *gin.Context) { abort(c, http.StatusMethodNotAllowed, "请求方法不支持") })

	auth := authHandler{service: deps.Auth, errs: errorWriter{logger: deps.Logger}}
	engine.GET("/health", healthHandler{checks: deps.Checks, logger: deps.Logger}.get)

	public := engine.Group("/api/im", limitBody(maxJSONBody))
	public.POST("/auth/register", auth.register)
	public.POST("/auth/login", auth.login)

	private := engine.Group("/api/im", requireUser(deps.Auth, auth.errs), limitBody(maxJSONBody))
	private.GET("/auth/me", auth.me)
	private.POST("/auth/logout", auth.logout)
	return engine
}
