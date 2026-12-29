package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"agenthub/internal/domain/identity"
)

type registerRequest struct {
	Username    string `json:"username" binding:"required"`
	Email       string `json:"email" binding:"required"`
	Password    string `json:"password" binding:"required"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type userResponse struct {
	UserID      string  `json:"user_id"`
	Username    string  `json:"username"`
	Email       string  `json:"email"`
	DisplayName string  `json:"display_name"`
	AvatarURL   string  `json:"avatar_url"`
	CreatedAt   float64 `json:"created_at"`
	UpdatedAt   float64 `json:"updated_at"`
}

type loginResponse struct {
	User  userResponse `json:"user"`
	Token string       `json:"token"`
}

type authHandler struct {
	service AuthService
	errs    errorWriter
}

func (h authHandler) register(c *gin.Context) {
	var req registerRequest
	if !bindJSON(c, &req) {
		return
	}
	login, err := h.service.Register(c.Request.Context(), identity.Registration(req))
	h.respondLogin(c, login, err)
}

func (h authHandler) login(c *gin.Context) {
	var req loginRequest
	if !bindJSON(c, &req) {
		return
	}
	login, err := h.service.Login(c.Request.Context(), req.Username, req.Password)
	h.respondLogin(c, login, err)
}

func (h authHandler) respondLogin(c *gin.Context, login identity.Login, err error) {
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	item(c, loginResponse{User: toUserResponse(login.User), Token: login.Token})
}

func (h authHandler) me(c *gin.Context) { item(c, toUserResponse(currentUser(c))) }

func (h authHandler) logout(c *gin.Context) {
	if err := h.service.Logout(c.Request.Context(), currentToken(c)); err != nil {
		h.errs.write(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	item(c, gin.H{"logged_out": true})
}

func item(c *gin.Context, value any) { c.JSON(http.StatusOK, gin.H{"item": value}) }

func toUserResponse(u identity.User) userResponse {
	return userResponse{
		UserID: u.ID, Username: u.Username, Email: u.Email, DisplayName: u.DisplayName,
		AvatarURL: u.AvatarURL, CreatedAt: unixSeconds(u.CreatedAt), UpdatedAt: unixSeconds(u.UpdatedAt),
	}
}

// unixSeconds 返回带小数的秒数，与前端现在使用的时间格式一致。
func unixSeconds(t time.Time) float64 { return float64(t.UnixMilli()) / 1000 }
