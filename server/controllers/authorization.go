package controllers

import (
	"net/http"

	"hammond/db"

	"github.com/gin-gonic/gin"
)

func forbidden(c *gin.Context) {
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "resource access denied"})
}

func checkVehicleAccess(c *gin.Context, id string, owner bool) bool {
	check := db.VehicleAccessibleBy
	if owner {
		check = db.VehicleOwnedBy
	}
	ok, err := check(db.DB, id, c.GetString("userId"))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "unable to check resource access"})
		return false
	}
	if !ok {
		forbidden(c)
		return false
	}
	return true
}

func requireVehicleAccess(owner bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if checkVehicleAccess(c, c.Param("id"), owner) {
			c.Next()
		}
	}
}

// A nested transaction ID must belong to the vehicle in the route,
// not merely be an otherwise valid transaction ID.
func requireVehicleTransaction(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var count int64
		// kind is a constant supplied at route registration, never input.
		err := db.DB.Table(kind).
			Where("id = ? AND vehicle_id = ? AND deleted_at IS NULL", c.Param("subId"), c.Param("id")).
			Count(&count).Error
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{})
			return
		}
		if count != 1 {
			c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": "transaction not found for vehicle"})
			return
		}
		c.Next()
	}
}

func checkTransactionAuthor(c *gin.Context, vehicleID, userID, originalUserID string) bool {
	if vehicleID != c.Param("id") {
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": "vehicle ID must match route"})
		return false
	}
	// Preserve historical attribution, even when the original driver
	// has subsequently been removed from the vehicle.
	if originalUserID != "" && userID == originalUserID {
		return true
	}
	ok, err := db.VehicleAccessibleBy(db.DB, vehicleID, userID)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{})
		return false
	}
	if !ok {
		forbidden(c)
		return false
	}
	return true
}

func requireQuickEntryOwner() gin.HandlerFunc {
	return func(c *gin.Context) {
		var count int64
		err := db.DB.Model(&db.QuickEntry{}).
			Where("id = ? AND user_id = ? AND deleted_at IS NULL", c.Param("id"), c.GetString("userId")).
			Count(&count).Error
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{})
			return
		}
		if count != 1 {
			c.AbortWithStatusJSON(http.StatusUnprocessableEntity, gin.H{"error": "receipt not found"})
			return
		}
		c.Next()
	}
}

func requireAttachmentAccess() gin.HandlerFunc {
	return func(c *gin.Context) {
		ok, err := db.AttachmentAccessibleBy(db.DB, c.Param("id"), c.GetString("userId"))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{})
			return
		}
		if !ok {
			forbidden(c)
			return
		}
		c.Next()
	}
}
