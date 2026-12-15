package db

import (
	"time"

	"gorm.io/gorm"
)

// Only SHA-256 digests of cryptographically random bearer credentials
// are stored. Refresh sessions expire absolutely, and access grants
// cannot outlive their parent session.
type AuthSession struct {
	Digest    string    `gorm:"primaryKey;size:64" json:"-"`
	UserID    string    `gorm:"index;not null" json:"-"`
	CreatedAt time.Time
	ExpiresAt time.Time `gorm:"index;not null"`
}

type AuthAccessToken struct {
	Digest        string    `gorm:"primaryKey;size:64" json:"-"`
	SessionDigest string    `gorm:"index;not null" json:"-"`
	CreatedAt     time.Time
	ExpiresAt     time.Time `gorm:"index;not null"`
}

// Revoking a session invalidates all of its access grants. Call this
// inside the same transaction as password changes and account disabling.
func RevokeUserSessions(tx *gorm.DB, userID string) error {
	sessions := tx.Model(&AuthSession{}).Select("digest").Where("user_id = ?", userID)
	if err := tx.Where("session_digest IN (?)", sessions).Delete(&AuthAccessToken{}).Error; err != nil {
		return err
	}
	return tx.Where("user_id = ?", userID).Delete(&AuthSession{}).Error
}
