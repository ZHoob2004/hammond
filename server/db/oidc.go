package db

import "time"

// Issuer and subject are the identity. Email is neither a stable ID
// nor sufficient proof of ownership of an existing local account.
type OIDCIdentity struct {
	Issuer    string `gorm:"primaryKey;uniqueIndex:idx_oidc_user_issuer;size:512" json:"-"`
	Subject   string `gorm:"primaryKey;size:255" json:"-"`
	UserID    string `gorm:"uniqueIndex:idx_oidc_user_issuer;not null" json:"-"`
	CreatedAt time.Time
}

// A one-time server-side login/link transaction, bound to the browser.
// Provider tokens are never persisted.
type OIDCFlow struct {
	StateDigest   string `gorm:"primaryKey;size:64"`
	BrowserDigest string `gorm:"index;not null"`
	Nonce         string
	Verifier      string
	Issuer        string
	ClientID      string
	RedirectURL   string
	ReturnTo      string
	LinkUserID    string
	LinkSession   string
	ExpiresAt     time.Time `gorm:"index;not null"`
}
