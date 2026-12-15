package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"hammond/db"
	"hammond/models"

	"gorm.io/gorm"
)

const (
	// Preserve the existing access lifetime for compatibility with
	// long-lived entry forms. Refresh sessions have an absolute lifetime.
	accessLifetime = 72 * time.Hour
	sessionLifetime = 20 * 24 * time.Hour
	accessPrefix = "ha_"
	refreshPrefix = "hr_"
)

var ErrInvalidSession = errors.New("invalid or expired session")

func newCredential(prefix string) (string, string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", "", err
	}
	token := prefix + base64.RawURLEncoding.EncodeToString(random[:])
	return token, credentialDigest(token), nil
}

func credentialDigest(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func typedDigest(token, prefix string) (string, bool) {
	if !strings.HasPrefix(token, prefix) || len(token) != len(prefix)+43 {
		return "", false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token[len(prefix):])
	if err != nil || len(decoded) != 32 {
		return "", false
	}
	return credentialDigest(token), true
}

// Authentication always uses the current account record, never a role
// supplied by a token. Base.DeletedAt is a pointer, not gorm.DeletedAt.
func activeUserQuery(tx *gorm.DB) *gorm.DB {
	return tx.Where("users.deleted_at IS NULL AND COALESCE(users.is_disabled, 0) = 0").
		Where("users.role IN ?", []db.Role{db.ADMIN, db.USER})
}

func sessionResponse(user db.User, access, refresh string) models.LoginResponse {
	return models.LoginResponse{
		Name: user.Name, Email: user.Email, Role: user.RoleDetail().Key,
		Token: access, RefreshToken: refresh,
	}
}

func createAccessGrant(tx *gorm.DB, session db.AuthSession, now time.Time) (string, error) {
	token, digest, err := newCredential(accessPrefix)
	if err != nil {
		return "", err
	}
	expiry := now.Add(accessLifetime)
	if expiry.After(session.ExpiresAt) {
		expiry = session.ExpiresAt
	}
	if err := tx.Create(&db.AuthAccessToken{
		Digest: digest, SessionDigest: session.Digest, ExpiresAt: expiry,
	}).Error; err != nil {
		return "", err
	}
	return token, nil
}

func cleanupExpiredSessions(tx *gorm.DB, now time.Time) error {
	if err := tx.Where("julianday(expires_at) <= julianday(?) OR session_digest NOT IN (SELECT digest FROM auth_sessions WHERE julianday(expires_at) > julianday(?))", now, now).
		Delete(&db.AuthAccessToken{}).Error; err != nil {
		return err
	}
	return tx.Where("julianday(expires_at) <= julianday(?)", now).Delete(&db.AuthSession{}).Error
}

// IssueSession is reusable by OIDC after the identity has been verified
// and linked to a local user. Checking the current password hash here
// also prevents a concurrent password change from reviving a local login.
func IssueSession(user db.User) (models.LoginResponse, error) {
	var response models.LoginResponse
	refresh, digest, err := newCredential(refreshPrefix)
	if err != nil {
		return response, err
	}
	now := time.Now().UTC()
	err = db.DB.Transaction(func(tx *gorm.DB) error {
		// Acquire the SQLite writer before checking the account. Account
		// disable/password changes and session issuance cannot interleave.
		if err := cleanupExpiredSessions(tx, now); err != nil {
			return err
		}
		var current db.User
		if err := activeUserQuery(tx.Model(&db.User{})).
			Where("users.id = ? AND users.password = ?", user.ID, user.Password).Take(&current).Error; err != nil {
			return ErrInvalidSession
		}
		session := db.AuthSession{Digest: digest, UserID: current.ID, ExpiresAt: now.Add(sessionLifetime)}
		if err := tx.Create(&session).Error; err != nil {
			return err
		}
		access, err := createAccessGrant(tx, session, now)
		if err != nil {
			return err
		}
		response = sessionResponse(current, access, refresh)
		return nil
	})
	return response, err
}

func AuthenticateAccess(token string) (db.User, error) {
	var user db.User
	digest, ok := typedDigest(token, accessPrefix)
	if !ok {
		return user, ErrInvalidSession
	}
	now := time.Now().UTC()
	err := activeUserQuery(db.DB.Model(&db.User{})).
		Select("users.*").
		Joins("JOIN auth_sessions ON auth_sessions.user_id = users.id").
		Joins("JOIN auth_access_tokens ON auth_access_tokens.session_digest = auth_sessions.digest").
		Where("auth_access_tokens.digest = ? AND julianday(auth_access_tokens.expires_at) > julianday(?) AND julianday(auth_sessions.expires_at) > julianday(?)", digest, now, now).
		Take(&user).Error
	if err != nil {
		return db.User{}, ErrInvalidSession
	}
	return user, nil
}

// A refresh credential is never accepted as an API access credential.
// Refresh only needs the refresh credential, so expired access tokens
// can be renewed. A still-valid access token for the same session can
// be reused, avoiding grant churn on every frontend navigation.
func RefreshSession(refresh, existingAccess string) (models.LoginResponse, error) {
	var response models.LoginResponse
	digest, ok := typedDigest(refresh, refreshPrefix)
	if !ok {
		return response, ErrInvalidSession
	}
	now := time.Now().UTC()
	var session db.AuthSession
	if err := db.DB.Where("digest = ? AND julianday(expires_at) > julianday(?)", digest, now).Take(&session).Error; err != nil {
		return response, ErrInvalidSession
	}
	var user db.User
	if err := activeUserQuery(db.DB.Model(&db.User{})).Where("users.id = ?", session.UserID).Take(&user).Error; err != nil {
		return response, ErrInvalidSession
	}
	if accessDigest, ok := typedDigest(existingAccess, accessPrefix); ok {
		var count int64
		if err := db.DB.Model(&db.AuthAccessToken{}).
			Where("digest = ? AND session_digest = ? AND julianday(expires_at) > julianday(?)", accessDigest, digest, now.Add(time.Hour)).
			Count(&count).Error; err != nil {
			return response, err
		}
		if count == 1 {
			return sessionResponse(user, existingAccess, refresh), nil
		}
	}
	// A grant created concurrently with revocation is unusable because
	// access authentication also requires its live parent session.
	var access string
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		if err := cleanupExpiredSessions(tx, now); err != nil {
			return err
		}
		// Re-read the live session after acquiring the writer lock.
		if err := tx.Where("digest = ? AND julianday(expires_at) > julianday(?)", digest, now).Take(&session).Error; err != nil {
			return ErrInvalidSession
		}
		if err := activeUserQuery(tx.Model(&db.User{})).Where("users.id = ?", session.UserID).Take(&user).Error; err != nil {
			return ErrInvalidSession
		}
		var err error
		access, err = createAccessGrant(tx, session, now)
		return err
	})
	if err != nil {
		return response, err
	}
	return sessionResponse(user, access, refresh), nil
}

func LogoutSession(refresh string) error {
	digest, ok := typedDigest(refresh, refreshPrefix)
	if !ok {
		return ErrInvalidSession
	}
	// Delete the parent first in the transaction. Logout is idempotent.
	return db.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("digest = ?", digest).Delete(&db.AuthSession{}).Error; err != nil {
			return err
		}
		return tx.Where("session_digest = ?", digest).Delete(&db.AuthAccessToken{}).Error
	})
}

// RevokeBrowserSession revokes every presented browser session, including
// a live access grant when its refresh cookie is missing or mismatched.
// Cancel any pending OIDC login/link for the same browser in the same
// transaction. Malformed credentials have no effect.
func RevokeBrowserSession(refresh, access, flow string) error {
	refreshDigest, hasRefresh := typedDigest(refresh, refreshPrefix)
	accessDigest, hasAccess := typedDigest(access, accessPrefix)
	hasFlow := len(flow) == 43
	if !hasRefresh && !hasAccess && !hasFlow {
		return nil
	}
	return db.DB.Transaction(func(tx *gorm.DB) error {
		digests := make([]string, 0, 2)
		if hasRefresh {
			digests = append(digests, refreshDigest)
		}
		if hasAccess {
			var grant db.AuthAccessToken
			err := tx.Where("digest = ? AND julianday(expires_at) > julianday(?)",
				accessDigest, time.Now().UTC()).Take(&grant).Error
			if err == nil {
				digests = append(digests, grant.SessionDigest)
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		if len(digests) != 0 {
			if err := tx.Where("digest IN ?", digests).Delete(&db.AuthSession{}).Error; err != nil {
				return err
			}
			if err := tx.Where("session_digest IN ?", digests).Delete(&db.AuthAccessToken{}).Error; err != nil {
				return err
			}
		}
		if hasFlow {
			if err := tx.Where("browser_digest = ?", credentialDigest(flow)).Delete(&db.OIDCFlow{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
