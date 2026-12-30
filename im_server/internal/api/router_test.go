package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/identity"
	"agenthub/internal/infra/interfaces"
)

type stubAuth struct{ err error }

// testUser 用真实的注册流程得到，密码哈希里带有密码原文。
var testUser = func() *identity.User {
	service, err := identity.NewService(identity.Deps{Users: stubStore{}, Sessions: stubSessions{}, Hasher: stubHasher{},
		Tokens: stubTokens{}, IDs: stubTokens{}, Now: func() time.Time { return time.UnixMilli(1500) }})
	if err != nil {
		panic(err)
	}
	login, err := service.Register(context.Background(), identity.Registration{Username: "alice", Email: "a@x", Password: "top-secret"})
	if err != nil {
		panic(err)
	}
	return login.User
}()

type stubStore struct{ interfaces.UserRepository }

func (stubStore) Create(context.Context, interfaces.UserRecord) error { return nil }

type stubSessions struct{ interfaces.SessionRepository }

func (stubSessions) Create(context.Context, interfaces.SessionRecord) error { return nil }

type stubHasher struct{ interfaces.PasswordHasher }

func (stubHasher) Hash(password string) (string, error) { return "hash:" + password, nil }

type stubTokens struct{}

func (stubTokens) New() (string, error)       { return "good", nil }
func (stubTokens) Digest(token string) string { return token }
func (stubTokens) NewID() string              { return "u1" }

func (s stubAuth) Register(context.Context, identity.Registration) (identity.Login, error) {
	return identity.Login{User: testUser, Token: "good"}, s.err
}

func (s stubAuth) Login(context.Context, string, string) (identity.Login, error) {
	return identity.Login{User: testUser, Token: "good"}, s.err
}

func (s stubAuth) Authenticate(_ context.Context, token string) (*identity.User, error) {
	if token != "good" {
		return nil, identity.ErrSessionInvalid
	}
	return testUser, nil
}

func (s stubAuth) Logout(context.Context, string) error { return s.err }

type stubPing struct{ err error }

func (p stubPing) Ping(context.Context) error { return p.err }

func newTestRouter(t *testing.T, auth AuthService, mongo error) (*gin.Engine, *strings.Builder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logs := &strings.Builder{}
	return NewRouter(Deps{
		Auth: auth, Logger: slog.New(slog.NewJSONHandler(logs, nil)),
		Checks: map[string]Pinger{"mongo": stubPing{mongo}, "redis": stubPing{}},
	}), logs
}

func call(router http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// 列出全部路由，除公开的三个以外，没有令牌都必须返回 401。
func TestEveryRouteRequiresToken(t *testing.T) {
	router, _ := newTestRouter(t, stubAuth{}, nil)
	public := map[string]bool{
		"GET /health": true, "POST /api/im/auth/register": true, "POST /api/im/auth/login": true,
	}
	checked := 0
	for _, route := range router.Routes() {
		if public[route.Method+" "+route.Path] {
			continue
		}
		checked++
		for _, header := range []string{"", "Bearer", "Bearer ", "Basic good", "Bearer bad"} {
			rec := call(router, route.Method, route.Path, header, "")
			assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s %q", route.Method, route.Path, header)
		}
	}
	assert.Positive(t, checked)
}

func TestMeHidesPasswordHash(t *testing.T) {
	router, _ := newTestRouter(t, stubAuth{}, nil)
	rec := call(router, http.MethodGet, "/api/im/auth/me", "bearer good", "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "top-secret")
	var body struct{ Item identity.UserView }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "u1", body.Item.UserID)
	assert.InDelta(t, 1.5, body.Item.CreatedAt, 0.0001)
}

func TestLoginErrors(t *testing.T) {
	const body = `{"username":"alice","password":"secret1"}`
	cases := []struct {
		err    error
		body   string
		status int
		detail string
	}{
		{nil, `{"username":"alice"}`, 422, "请求格式不正确"},
		{nil, `not json`, 422, "请求格式不正确"},
		{identity.ErrInvalidCredentials, body, 401, "用户名或密码错误"},
		{errors.New("dial mongo 10.0.0.1"), body, 500, "服务器内部错误"},
	}
	for _, tc := range cases {
		router, logs := newTestRouter(t, stubAuth{err: tc.err}, nil)
		rec := call(router, http.MethodPost, "/api/im/auth/login", "", tc.body)
		assert.Equal(t, tc.status, rec.Code)
		assert.JSONEq(t, `{"detail":"`+tc.detail+`"}`, rec.Body.String())
		assert.NotContains(t, logs.String(), "secret1")
	}
}

func TestBodyLimitAndUnknownRoute(t *testing.T) {
	router, _ := newTestRouter(t, stubAuth{}, nil)
	big := `{"username":"` + strings.Repeat("a", maxJSONBody) + `","password":"x"}`
	assert.Equal(t, http.StatusRequestEntityTooLarge, call(router, http.MethodPost, "/api/im/auth/login", "", big).Code)
	assert.Equal(t, http.StatusNotFound, call(router, http.MethodGet, "/nope", "", "").Code)
	assert.Equal(t, http.StatusMethodNotAllowed, call(router, http.MethodGet, "/api/im/auth/login", "", "").Code)
}

func TestTokenIsNotLogged(t *testing.T) {
	router, logs := newTestRouter(t, stubAuth{}, nil)
	call(router, http.MethodGet, "/api/im/auth/me", "Bearer very-private-token", "")
	assert.Contains(t, logs.String(), "/api/im/auth/me")
	assert.NotContains(t, logs.String(), "very-private-token")
}

func TestHealth(t *testing.T) {
	router, _ := newTestRouter(t, stubAuth{}, nil)
	assert.Equal(t, http.StatusOK, call(router, http.MethodGet, "/health", "", "").Code)
	router, _ = newTestRouter(t, stubAuth{}, errors.New("mongodb://user:pass@host down"))
	rec := call(router, http.MethodGet, "/health", "", "")
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.JSONEq(t, `{"service":"im_server","status":"unavailable","mongo":"unavailable","redis":"ok"}`, rec.Body.String())
}
