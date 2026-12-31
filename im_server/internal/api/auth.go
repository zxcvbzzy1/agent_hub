package api

import (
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

type loginResponse struct {
	User  identity.UserView `json:"user"`
	Token string            `json:"token"`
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
	item(c, loginResponse{User: login.User.View(), Token: login.Token})
}

func (h authHandler) me(c *gin.Context) { item(c, currentUser(c).View()) }

func (h authHandler) logout(c *gin.Context) {
	if err := h.service.Logout(c.Request.Context(), currentToken(c)); err != nil {
		h.errs.write(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	item(c, gin.H{"logged_out": true})
}
