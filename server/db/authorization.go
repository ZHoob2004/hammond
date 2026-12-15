package db

import "gorm.io/gorm"

// Vehicle access is an active association, not an application-wide role.
// This applies equally to administrators and ordinary users.
func VehicleAccessibleBy(tx *gorm.DB, vehicleID, userID string) (bool, error) {
	var count int64
	err := tx.Table("user_vehicles").
		Joins("JOIN vehicles ON vehicles.id = user_vehicles.vehicle_id").
		Joins("JOIN users ON users.id = user_vehicles.user_id").
		Where("user_vehicles.vehicle_id = ? AND user_vehicles.user_id = ?", vehicleID, userID).
		Where("user_vehicles.deleted_at IS NULL AND vehicles.deleted_at IS NULL AND users.deleted_at IS NULL AND COALESCE(users.is_disabled, 0) = 0").
		Count(&count).Error
	return count > 0, err
}

func AttachmentAccessibleBy(tx *gorm.DB, attachmentID, userID string) (bool, error) {
	var count int64
	// The uploader and members of an attached vehicle can read the
	// file. An unrelated admin has no implicit file access.
	err := tx.Table("attachments").
		Where("attachments.id = ? AND attachments.deleted_at IS NULL", attachmentID).
		Where(`attachments.user_id = ? OR EXISTS (
			SELECT 1 FROM vehicle_attachments va
			JOIN vehicles v ON v.id = va.vehicle_id
			JOIN user_vehicles uv ON uv.vehicle_id = v.id
			WHERE va.attachment_id = attachments.id AND uv.user_id = ?
			AND va.deleted_at IS NULL AND uv.deleted_at IS NULL AND v.deleted_at IS NULL
		)`, userID, userID).
		Count(&count).Error
	return count > 0, err
}
