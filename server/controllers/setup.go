package controllers

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
	"sync"

	"hammond/common"
	"hammond/db"
	"hammond/models"
	"hammond/service"

	"github.com/gin-gonic/gin"
)

// Serialize first-run initialization and migration within the server.
// The DB also checks the guard inside the initialization transaction.
var setupMutex sync.Mutex

func RegisterSetupController(router *gin.RouterGroup) {
	router.POST("/clarkson/check", canMigrate)
	router.POST("/clarkson/migrate", migrate)
	router.GET("/system/status", appInitialized)
}

func appInitialized(c *gin.Context) {
	canInitialize, err := service.CanInitializeSystem()
	if err != nil && !errors.Is(err, db.ErrAlreadyInitialized) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "unable to determine initialization status"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"initialized": !canInitialize, "message": "",
		"clarksonMigrationEnabled": canInitialize && clarksonEnabled()})
}

func clarksonEnabled() bool {
	return os.Getenv("HAMMOND_ENABLE_CLARKSON_MIGRATION") == "true" && os.Getenv("HAMMOND_CLARKSON_DSN") != ""
}

func allowClarkson(c *gin.Context) bool {
	// Legacy migration opens an operator-provided MySQL connection.
	// Do not expose that first-run feature unless the operator opted in.
	if !clarksonEnabled() {
		c.JSON(http.StatusForbidden, gin.H{"error": "Clarkson migration is disabled"})
		return false
	}
	canInitialize, err := service.CanInitializeSystem()
	if !canInitialize || err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "initialization unavailable"})
		return false
	}
	return true
}

func canMigrate(c *gin.Context) {
	setupMutex.Lock()
	defer setupMutex.Unlock()
	if !allowClarkson(c) {
		return
	}
	var req models.ClarksonMigrationModel
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.Url), []byte(os.Getenv("HAMMOND_CLARKSON_DSN"))) != 1 {
		forbidden(c)
		return
	}
	ok, data, err := db.CanMigrate(req.Url)
	message := ""
	if err != nil {
		message = "unable to inspect Clarkson database"
	}
	c.JSON(http.StatusOK, gin.H{"canMigrate": ok, "data": data, "message": message})
}

func migrate(c *gin.Context) {
	setupMutex.Lock()
	defer setupMutex.Unlock()
	if !allowClarkson(c) {
		return
	}
	var req models.ClarksonMigrationModel
	if err := c.ShouldBind(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return
	}
	if subtle.ConstantTimeCompare([]byte(req.Url), []byte(os.Getenv("HAMMOND_CLARKSON_DSN"))) != 1 {
		forbidden(c)
		return
	}
	ok, err := db.MigrateClarkson(req.Url)
	if err != nil || !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Clarkson migration failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
