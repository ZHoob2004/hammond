package controllers

import (
	"errors"
	"net/http"

	"hammond/common"
	"hammond/models"
	"hammond/service"

	"github.com/gin-gonic/gin"
)

func bulkUnitError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, service.ErrBulkUnitForbidden):
		status = http.StatusForbidden
	case errors.Is(err, service.ErrBulkUnitStale):
		status = http.StatusConflict
	case errors.Is(err, service.ErrBulkUnitInvalid):
		status = http.StatusUnprocessableEntity
	}
	c.JSON(status, common.NewError("bulkUnits", err))
}

func previewBulkUnits(c *gin.Context) {
	var req models.BulkUnitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return
	}
	result, err := service.PreviewBulkUnits(c.Param("id"), c.MustGet("userId").(string), req)
	if err != nil {
		bulkUnitError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func applyBulkUnits(c *gin.Context) {
	var req models.BulkUnitApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return
	}
	result, err := service.ApplyBulkUnits(c.Param("id"), c.MustGet("userId").(string), req)
	if err != nil {
		bulkUnitError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
