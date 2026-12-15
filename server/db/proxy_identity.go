package db

import "time"

// A trusted proxy username is an external identity in a separate
// namespace from OIDC issuer/subject. Do not use mutable email as the key.
// One proxy identity per local user prevents silent identity replacement.
type ProxyIdentity struct {
	Namespace string    `gorm:"primaryKey;size:128" json:"-"`
	Subject   string    `gorm:"primaryKey;size:255" json:"-"`
	UserID    string    `gorm:"uniqueIndex;not null" json:"-"`
	CreatedAt time.Time
}
