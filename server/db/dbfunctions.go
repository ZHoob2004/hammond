package db

import (
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrAlreadyInitialized = errors.New("system already initialized")

func CanInitializeSystem() (bool, error) {
	var count int64
	if err := DB.Table("users").Count(&count).Error; err != nil {
		return false, err
	}
	if count != 0 {
		return false, ErrAlreadyInitialized
	}
	return true, nil
}

func CreateUser(user *User) error {
	tx := DB.Create(&user)
	return tx.Error
}
func UpdateUser(user *User) error {
	tx := DB.Omit(clause.Associations).Save(&user)
	return tx.Error
}
func FindOneUser(condition interface{}) (User, error) {

	var model User
	err := DB.Where(condition).First(&model).Error
	return model, err
}
func SetDisabledStatusForUser(userID string, disabled bool) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&User{}).Where("id = ? AND role = ? AND deleted_at IS NULL", userID, USER).Update("is_disabled", disabled)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("active non-administrator account required")
		}
		if disabled {
			return RevokeUserSessions(tx, userID)
		}
		return nil
	})
}
func GetAllUsers() (*[]User, error) {

	sorting := "created_at desc"
	var users []User
	result := DB.Where("deleted_at IS NULL").Order(sorting).Find(&users)
	return &users, result.Error
}

// Sort transaction timestamps as instants, not lexicographic offset strings.
// Equal timestamps (including date-only imports) use physical odometer,
// creation time and finally ID to produce one deterministic order.
const transactionOrder = "julianday(date) DESC, CASE distance_unit WHEN 0 THEN odo_reading * 1.609344 ELSE odo_reading END DESC, julianday(created_at) DESC, id DESC"

func orderedTransactions(query *gorm.DB) *gorm.DB {
	return query.Where("deleted_at IS NULL").Order(transactionOrder)
}

func GetAllVehicles(sorting string) (*[]Vehicle, error) {
	if sorting == "" {
		sorting = "created_at desc"
	}
	var vehicles []Vehicle
	result := DB.Where("deleted_at IS NULL").Preload("Fillups", orderedTransactions).Preload("Expenses", orderedTransactions).Order(sorting).Find(&vehicles)
	return &vehicles, result.Error
}

func GetVehicleOwner(vehicleId string) (string, error) {
	var mapping UserVehicle

	tx := DB.Where("vehicle_id = ? AND is_owner = 1 AND deleted_at IS NULL", vehicleId).First(&mapping)

	if tx.Error != nil {
		return "", tx.Error
	}
	return mapping.UserID, nil
}

func GetVehicleUsers(vehicleId string) (*[]UserVehicle, error) {
	var mapping []UserVehicle

	tx := DB.Preload("User", "deleted_at IS NULL").Where("vehicle_id = ? AND deleted_at IS NULL", vehicleId).Find(&mapping)

	if tx.Error != nil {
		return nil, tx.Error
	}
	return &mapping, nil
}

func ShareVehicle(vehicleID, ownerID, userID string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		// Acquire the writer before checking ownership. The update is
		// intentionally a no-op for already-shared users.
		if err := tx.Exec("UPDATE vehicles SET id = id WHERE id = ? AND deleted_at IS NULL", vehicleID).Error; err != nil {
			return err
		}
		ok, err := VehicleOwnedBy(tx, vehicleID, ownerID)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("vehicle owner required")
		}
		var count int64
		if err := tx.Model(&User{}).Where("id = ? AND deleted_at IS NULL AND COALESCE(is_disabled, 0) = 0", userID).Count(&count).Error; err != nil {
			return err
		}
		if count != 1 {
			return errors.New("active target account required")
		}
		var mapping UserVehicle
		err = tx.Where("vehicle_id = ? AND user_id = ?", vehicleID, userID).First(&mapping).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Omit(clause.Associations).Create(&UserVehicle{UserID: userID, VehicleID: vehicleID}).Error
		}
		if err != nil {
			return err
		}
		if mapping.DeletedAt != nil {
			return tx.Model(&UserVehicle{}).Where("id = ?", mapping.ID).
				Updates(map[string]interface{}{"deleted_at": nil, "is_owner": false}).Error
		}
		return nil
	})
}
func TransferVehicle(vehicleID, ownerID, newUserID string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE vehicles SET id = id WHERE id = ? AND deleted_at IS NULL", vehicleID).Error; err != nil {
			return err
		}
		ok, err := VehicleOwnedBy(tx, vehicleID, ownerID)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("vehicle owner required")
		}
		if ownerID == newUserID {
			return nil
		}
		ok, err = VehicleAccessibleBy(tx, vehicleID, newUserID)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("target must be an active shared driver")
		}
		demote := tx.Model(&UserVehicle{}).
			Where("vehicle_id = ? AND user_id = ? AND is_owner = ? AND deleted_at IS NULL", vehicleID, ownerID, true).
			Update("is_owner", false)
		if demote.Error != nil || demote.RowsAffected != 1 {
			return errors.New("unable to update previous owner")
		}
		promote := tx.Model(&UserVehicle{}).
			Where("vehicle_id = ? AND user_id = ? AND deleted_at IS NULL", vehicleID, newUserID).
			Update("is_owner", true)
		if promote.Error != nil || promote.RowsAffected != 1 {
			return errors.New("unable to update new owner")
		}
		return nil
	})
}

func UnshareVehicle(vehicleID, ownerID, userID string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE vehicles SET id = id WHERE id = ? AND deleted_at IS NULL", vehicleID).Error; err != nil {
			return err
		}
		ok, err := VehicleOwnedBy(tx, vehicleID, ownerID)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("vehicle owner required")
		}
		if ownerID == userID {
			return errors.New("cannot unshare owner")
		}
		return tx.Where("vehicle_id = ? AND user_id = ? AND is_owner = ? AND deleted_at IS NULL", vehicleID, userID, false).
			Delete(&UserVehicle{}).Error
	})
}

func GetUserVehicles(id string) (*[]Vehicle, error) {
	toReturn := make([]Vehicle, 0)
	err := DB.Model(&Vehicle{}).Select("vehicles.*, user_vehicles.is_owner").
		Joins("JOIN user_vehicles ON user_vehicles.vehicle_id = vehicles.id").
		Joins("JOIN users ON users.id = user_vehicles.user_id").
		Where("user_vehicles.user_id = ? AND user_vehicles.deleted_at IS NULL AND vehicles.deleted_at IS NULL AND users.deleted_at IS NULL AND COALESCE(users.is_disabled, 0) = 0", id).
		Preload("Fillups", orderedTransactions).Preload("Expenses", orderedTransactions).
		Find(&toReturn).Error
	return &toReturn, err
}
func GetUserById(id string) (*User, error) {
	var data User
	result := DB.First(&data, "id=? AND deleted_at IS NULL", id)
	return &data, result.Error
}
// VehicleOwnedBy reports ownership for an active vehicle and active user
// association. Accept a transaction so callers can enforce ownership in
// the same database transaction as a mutation.
func VehicleOwnedBy(tx *gorm.DB, vehicleID, userID string) (bool, error) {
	if vehicleID == "" || userID == "" {
		return false, nil
	}
	var count int64
	err := tx.Table("user_vehicles").
		Joins("JOIN vehicles ON vehicles.id = user_vehicles.vehicle_id").
		Joins("JOIN users ON users.id = user_vehicles.user_id").
		Where("user_vehicles.vehicle_id = ? AND user_vehicles.user_id = ? AND user_vehicles.is_owner = ?", vehicleID, userID, true).
		Where("user_vehicles.deleted_at IS NULL AND vehicles.deleted_at IS NULL AND users.deleted_at IS NULL AND COALESCE(users.is_disabled, 0) = 0").
		Count(&count).Error
	return count > 0, err
}

func GetVehicleById(id string) (*Vehicle, error) {
	var vehicle Vehicle
	result := DB.Preload("Fillups", orderedTransactions).Preload("Expenses", orderedTransactions).
		First(&vehicle, "id=? AND deleted_at IS NULL", id)
	if result.Error != nil {
		return &vehicle, result.Error
	}
	// Return only the directory fields needed for sharing. Do not expose
	// every driver's email, preferences or role through a vehicle object.
	err := DB.Model(&User{}).Select("users.id, users.name").
		Joins("JOIN user_vehicles ON user_vehicles.user_id = users.id").
		Where("user_vehicles.vehicle_id = ? AND user_vehicles.deleted_at IS NULL AND users.deleted_at IS NULL", id).
		Find(&vehicle.Users).Error
	if err != nil {
		return &vehicle, err
	}
	attachments, err := GetVehicleAttachments(id)
	if err == nil {
		vehicle.Attachments = *attachments
	}
	return &vehicle, err
}
func GetFillupById(id string) (*Fillup, error) {
	var obj Fillup
	result := DB.Preload(clause.Associations).First(&obj, "id=? AND deleted_at IS NULL", id)
	return &obj, result.Error
}

func GetFillupsByVehicleId(id string) (*[]Fillup, error) {
	var obj []Fillup
	result := DB.Preload(clause.Associations).Where("vehicle_id = ? AND deleted_at IS NULL", id).Order(transactionOrder).Find(&obj)
	return &obj, result.Error
}
func GetLatestFillupsByVehicleId(id string) (*Fillup, error) {
	var obj Fillup
	result := DB.Preload(clause.Associations).Order(transactionOrder).First(&obj, &Fillup{VehicleID: id})
	return &obj, result.Error
}
func GetFillupsByVehicleIdSince(id string, since time.Time) (*[]Fillup, error) {
	var obj []Fillup
	result := DB.Where("julianday(date) >= julianday(?) AND vehicle_id = ?", since, id).Preload(clause.Associations).Order(transactionOrder).Find(&obj)
	return &obj, result.Error
}
func FindFillups(condition interface{}) (*[]Fillup, error) {

	var model []Fillup
	err := DB.Where(condition).Order(transactionOrder).Find(&model).Error
	return &model, err
}

func FindFillupsForDateRange(vehicleIds []string, start, end time.Time) (*[]Fillup, error) {

	var model []Fillup
	err := DB.Where("julianday(date) <= julianday(?) AND julianday(date) >= julianday(?) AND vehicle_id in ? AND deleted_at IS NULL", end, start, vehicleIds).Order(transactionOrder).Find(&model).Error
	return &model, err
}
func FindExpensesForDateRange(vehicleIds []string, start, end time.Time) (*[]Expense, error) {

	var model []Expense
	err := DB.Where("julianday(date) <= julianday(?) AND julianday(date) >= julianday(?) AND vehicle_id in ? AND deleted_at IS NULL", end, start, vehicleIds).Order(transactionOrder).Find(&model).Error
	return &model, err
}

func GetExpensesByVehicleId(id string) (*[]Expense, error) {
	var obj []Expense
	result := DB.Preload(clause.Associations).Where("vehicle_id = ? AND deleted_at IS NULL", id).Order(transactionOrder).Find(&obj)
	return &obj, result.Error
}
func GetLatestExpenseByVehicleId(id string) (*Expense, error) {
	var obj Expense
	result := DB.Preload(clause.Associations).Order(transactionOrder).First(&obj, &Expense{VehicleID: id})
	return &obj, result.Error
}
func GetExpenseById(id string) (*Expense, error) {
	var obj Expense
	result := DB.Preload(clause.Associations).First(&obj, "id=? AND deleted_at IS NULL", id)
	return &obj, result.Error
}

func DeleteVehicleById(id string) error {

	result := DB.Where("id=?", id).Delete(&Vehicle{})
	return result.Error
}
func DeleteFillupById(id string) error {

	result := DB.Where("id=?", id).Delete(&Fillup{})
	return result.Error
}
func DeleteExpenseById(id string) error {
	result := DB.Where("id=?", id).Delete(&Expense{})
	return result.Error
}

func DeleteFillupByVehicleId(id string) error {

	result := DB.Where("vehicle_id=?", id).Delete(&Fillup{})
	return result.Error
}
func DeleteExpenseByVehicleId(id string) error {
	result := DB.Where("vehicle_id=?", id).Delete(&Expense{})
	return result.Error
}

func GetAllQuickEntries(sorting string) (*[]QuickEntry, error) {
	if sorting == "" {
		sorting = "created_at desc"
	}
	var quickEntries []QuickEntry
	result := DB.Preload(clause.Associations).Where("deleted_at IS NULL").Order(sorting).Find(&quickEntries)
	return &quickEntries, result.Error
}
func GetQuickEntriesForUser(userId, sorting string) (*[]QuickEntry, error) {
	if sorting == "" {
		sorting = "created_at desc"
	}
	var quickEntries []QuickEntry
	result := DB.Preload(clause.Associations).Where("user_id = ? AND deleted_at IS NULL", userId).Order(sorting).Find(&quickEntries)
	return &quickEntries, result.Error
}
func GetQuickEntryById(id string) (*QuickEntry, error) {
	var quickEntry QuickEntry
	result := DB.Preload(clause.Associations).First(&quickEntry, "id=? AND deleted_at IS NULL", id)
	return &quickEntry, result.Error
}
func DeleteQuickEntryById(id string) error {
	result := DB.Where("id=?", id).Delete(&QuickEntry{})
	return result.Error
}
func UpdateQuickEntry(entry *QuickEntry) error {
	return DB.Save(entry).Error
}
func SetQuickEntryAsProcessed(id string, processDate time.Time) error {
	result := DB.Model(QuickEntry{}).Where("id=?", id).Update("process_date", processDate)
	return result.Error
}

func GetAttachmentById(id string) (*Attachment, error) {
	var entry Attachment
	result := DB.Preload(clause.Associations).First(&entry, "id=? AND deleted_at IS NULL", id)
	return &entry, result.Error
}
func GetVehicleAttachments(vehicleID string) (*[]Attachment, error) {
	attachments := make([]Attachment, 0)
	err := DB.Model(&Attachment{}).Select("attachments.*, vehicle_attachments.title").
		Joins("JOIN vehicle_attachments ON vehicle_attachments.attachment_id = attachments.id").
		Joins("JOIN vehicles ON vehicles.id = vehicle_attachments.vehicle_id").
		Where("vehicle_attachments.vehicle_id = ? AND vehicle_attachments.deleted_at IS NULL AND attachments.deleted_at IS NULL AND vehicles.deleted_at IS NULL", vehicleID).
		Find(&attachments).Error
	return &attachments, err
}
func GeAlertById(id string) (*VehicleAlert, error) {
	var alert VehicleAlert
	result := DB.Preload(clause.Associations).First(&alert, "id=?", id)
	return &alert, result.Error
}
func GetAlertOccurenceByAlertId(id string) (*[]AlertOccurance, error) {
	var alertOccurance []AlertOccurance
	result := DB.Preload(clause.Associations).Order("created_at desc").Find(&alertOccurance, "vehicle_alert_id=?", id)
	return &alertOccurance, result.Error
}

func GetUnprocessedAlertOccurances() (*[]AlertOccurance, error) {
	var alertOccurance []AlertOccurance
	result := DB.Preload(clause.Associations).Order("created_at desc").Find(&alertOccurance, "process_date is NULL")
	return &alertOccurance, result.Error
}
func MarkAlertOccuranceAsProcessed(id string, alertProcessType AlertType, date time.Time) error {
	tx := DB.Debug().Model(&AlertOccurance{}).Where("id= ?", id).
		Update("alert_process_type", alertProcessType).
		Update("process_date", date)
	return tx.Error

}

func UpdateSettings(setting *Setting) error {
	tx := DB.Save(&setting)
	return tx.Error
}
func GetOrCreateSetting() *Setting {
	var setting Setting
	result := DB.First(&setting)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		DB.Save(&Setting{})
		DB.First(&setting)
	}
	return &setting
}

func GetLock(name string) *JobLock {
	var jobLock JobLock
	result := DB.Where("name = ?", name).First(&jobLock)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return &JobLock{
			Name: name,
		}
	}
	return &jobLock
}
func Lock(name string, duration int) {
	jobLock := GetLock(name)
	if jobLock == nil {
		jobLock = &JobLock{
			Name: name,
		}
	}
	jobLock.Duration = duration
	jobLock.Date = time.Now()
	if jobLock.ID == "" {
		DB.Create(&jobLock)
	} else {
		DB.Save(&jobLock)
	}
}
func Unlock(name string) {
	jobLock := GetLock(name)
	if jobLock == nil {
		return
	}
	jobLock.Duration = 0
	jobLock.Date = time.Time{}
	DB.Save(&jobLock)
}

func UnlockMissedJobs() {
	var jobLocks []JobLock

	result := DB.Find(&jobLocks)
	if result.Error != nil {
		return
	}
	for _, job := range jobLocks {
		if (job.Date == time.Time{}) {
			continue
		}
		var duration = time.Duration(job.Duration)
		d := job.Date.Add(time.Minute * duration)
		if d.Before(time.Now()) {
			fmt.Println(job.Name + " is unlocked")
			Unlock(job.Name)
		}
	}
}
