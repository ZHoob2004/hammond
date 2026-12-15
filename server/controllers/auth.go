package controllers

import (
	"errors"
	"net/http"
	"strings"

	"hammond/common"
	"hammond/db"
	"hammond/models"
	"hammond/service"

	"github.com/gin-gonic/gin"
)

func RegisterAnonController(router *gin.RouterGroup) {
	router.POST("/login", userLogin)
	router.POST("/auth/initialize", initializeSystem)
	// A refresh token must work after the access token has expired.
	router.POST("/refresh", refresh)
	router.POST("/logout", logout)
	router.POST("/auth/browser/login", browserLogin)
	router.POST("/auth/browser/session", browserSession)
	router.POST("/auth/browser/logout", browserLogout)
	router.GET("/auth/proxy/config", proxyAuthConfig)
	registerOIDCRoutes(router)
}

func RegisterAuthController(router *gin.RouterGroup) {
	router.GET("/me", me)
	router.POST("/register", ShouldBeAdmin(), userRegister)
	router.POST("/changePassword", changePassword)
}

func ShouldBeAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		model, ok := c.Get("userModel")
		user, valid := model.(db.User)
		if !ok || !valid || user.ID == "" || user.Role != db.ADMIN {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "administrator required"})
			return
		}
		c.Next()
	}
}

func me(c *gin.Context) {
	user, err := service.GetUserById(c.GetString("userId"))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{})
		return
	}
	c.JSON(http.StatusOK, user)
}

func userRegister(c *gin.Context) {
	var req models.RegisterRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return
	}
	if req.Role == nil || (*req.Role != db.ADMIN && *req.Role != db.USER) {
		c.JSON(http.StatusUnprocessableEntity, common.NewError("role", errors.New("valid role required")))
		return
	}
	if err := service.CreateUser(&req, *req.Role); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewError("database", err))
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true})
}

func initializeSystem(c *gin.Context) {
	setupMutex.Lock()
	defer setupMutex.Unlock()
	var req models.RegisterRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return
	}
	if err := service.InitializeSystem(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewError("initializeSystem", err))
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true})
}

func passwordUser(c *gin.Context) (db.User, bool) {
	var req models.LoginRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return db.User{}, false
	}
	var user db.User
	err := db.DB.Where("email = ? AND deleted_at IS NULL AND COALESCE(is_disabled, 0) = 0", strings.ToLower(req.Email)).Take(&user).Error
	if err != nil || user.CheckPassword(req.Password) != nil {
		c.JSON(http.StatusForbidden, common.NewError("login", errors.New("invalid credentials or disabled account")))
		return db.User{}, false
	}
	return user, true
}

func passwordSession(c *gin.Context) (models.LoginResponse, bool) {
	user, ok := passwordUser(c)
	if !ok { return models.LoginResponse{}, false }
	response, err := service.IssueSession(user)
	if err != nil {
		c.JSON(http.StatusForbidden, common.NewError("login", errors.New("unable to establish session")))
		return models.LoginResponse{}, false
	}
	c.Header("Cache-Control", "no-store")
	return response, true
}

func userLogin(c *gin.Context) {
	if response, ok := passwordSession(c); ok {
		c.JSON(http.StatusOK, response)
	}
}

type refreshRequest struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

func refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{})
		return
	}
	response, err := service.RefreshSession(req.RefreshToken, authorizationToken(c))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, response)
}

func logout(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{})
		return
	}
	if err := service.LogoutSession(req.RefreshToken); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusNoContent)
}

func changePassword(c *gin.Context) {
	var req models.ChangePasswordRequest
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return
	}
	user := c.MustGet("userModel").(db.User)
	if user.CheckPassword(req.OldPassword) != nil {
		c.JSON(http.StatusForbidden, common.NewError("changePassword", errors.New("incorrect old password")))
		return
	}
	if err := service.ChangePassword(user, req.NewPassword); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewError("changePassword", err))
		return
	}
	c.JSON(http.StatusOK, true)
}
