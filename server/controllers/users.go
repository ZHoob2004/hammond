package controllers

import (
	"net/http"

	"hammond/common"
	"hammond/db"
	"hammond/models"
	"hammond/service"

	"github.com/gin-gonic/gin"
)

func RegisterUserController(router *gin.RouterGroup) {
	router.GET("/users", allUsers)
	router.POST("/users/:id/enable", ShouldBeAdmin(), enableUser)
	router.POST("/users/:id/disable", ShouldBeAdmin(), disableUser)
}

func allUsers(c *gin.Context) {
	users, err := db.GetAllUsers()
	if err != nil {
		c.JSON(http.StatusBadRequest, err)
		return
	}
	if c.MustGet("userModel").(db.User).Role == db.ADMIN {
		c.JSON(http.StatusOK, users)
		return
	}
	// Vehicle owners need a directory to share vehicles. Do not expose
	// other accounts' email, role, preferences, or vehicle data.
	type directoryEntry struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	directory := make([]directoryEntry, 0)
	for _, user := range *users {
		if !user.IsDisabled {
			directory = append(directory, directoryEntry{ID: user.ID, Name: user.Name})
		}
	}
	c.JSON(http.StatusOK, directory)
}
func enableUser(c *gin.Context) {
	var searchByIdQuery models.SearchByIdQuery
	if err := c.ShouldBindUri(&searchByIdQuery); err == nil {
		err := service.SetDisabledStatusForUser(searchByIdQuery.Id, false)
		if err != nil {
			c.JSON(http.StatusBadRequest, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{})
	} else {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
	}

}
func disableUser(c *gin.Context) {
	var searchByIdQuery models.SearchByIdQuery
	if err := c.ShouldBindUri(&searchByIdQuery); err == nil {
		err := service.SetDisabledStatusForUser(searchByIdQuery.Id, true)
		if err != nil {
			c.JSON(http.StatusBadRequest, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{})
	} else {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
	}

}
