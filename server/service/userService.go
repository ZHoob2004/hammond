package service

import (
	"errors"
	"strings"

	"hammond/db"
	"hammond/models"

	"gorm.io/gorm"
)

func newUser(model *models.RegisterRequest, role db.Role, currency string, unit db.DistanceUnit) (db.User, error) {
	user := db.User{
		Email: strings.ToLower(model.Email), Name: model.Name, Role: role,
		Currency: currency, DistanceUnit: unit, DateFormat: "MM/dd/yyyy",
	}
	err := user.SetPassword(model.Password)
	return user, err
}

func CreateUser(model *models.RegisterRequest, role db.Role) error {
	if role != db.ADMIN && role != db.USER {
		return errors.New("invalid role")
	}
	setting := db.GetOrCreateSetting()
	user, err := newUser(model, role, setting.Currency, setting.DistanceUnit)
	if err != nil {
		return err
	}
	return db.CreateUser(&user)
}

// Initialization is atomic. Count every account, even disabled/deleted
// accounts, and do not mistake a failed database query for an empty DB.
func InitializeSystem(model *models.RegisterRequest) error {
	if model.DistanceUnit == nil || !validDistanceUnit(*model.DistanceUnit) || strings.TrimSpace(model.Currency) == "" {
		return errors.New("currency and valid distance unit required")
	}
	user, err := newUser(model, db.ADMIN, model.Currency, *model.DistanceUnit)
	if err != nil {
		return err
	}
	return db.DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Table("users").Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return db.ErrAlreadyInitialized
		}
		var setting db.Setting
		err := tx.First(&setting).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		setting.Currency, setting.DistanceUnit = model.Currency, *model.DistanceUnit
		if err := tx.Save(&setting).Error; err != nil {
			return err
		}
		return tx.Create(&user).Error
	})
}

func GetUserById(id string) (*db.User, error) {
	var user db.User
	err := db.DB.Preload("Vehicles").Where("users.id = ? AND users.deleted_at IS NULL", id).Take(&user).Error
	return &user, err
}

func GetAllUsers() (*[]db.User, error) {
	return db.GetAllUsers()
}

func ChangePassword(user db.User, password string) error {
	old := user.Password
	if err := user.SetPassword(password); err != nil {
		return err
	}
	return db.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&db.User{}).
			Where("id = ? AND password = ? AND deleted_at IS NULL AND COALESCE(is_disabled, 0) = 0", user.ID, old).
			Update("password", user.Password)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrInvalidSession
		}
		return db.RevokeUserSessions(tx, user.ID)
	})
}

func SetDisabledStatusForUser(userID string, disabled bool) error {
	return db.SetDisabledStatusForUser(userID, disabled)
}
