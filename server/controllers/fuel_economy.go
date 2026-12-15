package controllers

import (
	"errors"
	"net/http"

	"hammond/common"
	"hammond/models"
	"hammond/service"

	"github.com/gin-gonic/gin"
)

func fuelEconomyError(c *gin.Context, err error) {
	status := http.StatusUnprocessableEntity
	if errors.Is(err, service.ErrFuelEconomyForbidden) {
		status = http.StatusForbidden
	}
	c.JSON(status, common.NewError("fuelEconomy", err))
}

func getFuelEconomyTotals(c *gin.Context) {
	result, err := service.GetFuelEconomyTotals(c.Param("id"), c.MustGet("userId").(string))
	if err != nil {
		fuelEconomyError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func previewFuelEconomy(c *gin.Context) {
	var draft models.FuelEconomyDraft
	if err := c.ShouldBindJSON(&draft); err != nil {
		c.JSON(http.StatusUnprocessableEntity, common.NewValidatorError(err))
		return
	}
	result, err := service.PreviewFuelEconomy(c.Param("id"), c.MustGet("userId").(string), draft)
	if err != nil {
		fuelEconomyError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
