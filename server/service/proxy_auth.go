package service

import (
	"errors"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"hammond/db"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrProxyAssertion = errors.New("untrusted or invalid proxy identity")
	ErrProxyLinkRequired = errors.New("proxy identity requires a local account link")
	ErrProxyLinkConflict = errors.New("proxy identity conflicts with an existing account link")
	ErrProxyAccount = errors.New("proxy account unavailable")
	proxyNamespacePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
	proxyHeaderPattern = regexp.MustCompile(`^(remote-|x-auth-|x-remote-|x-authenticated-)[a-z0-9][a-z0-9-]*$`)
)

type ProxyAuthConfig struct {
	Enabled, AutoLink, AutoProvision bool
	Namespace, UserHeader, EmailHeader, LogoutURL string
	Trusted []netip.Prefix
}

func LoadProxyAuthConfig() (ProxyAuthConfig, error) {
	cfg := ProxyAuthConfig{
		Enabled: os.Getenv("HAMMOND_PROXY_AUTH_ENABLED") == "true",
		AutoLink: os.Getenv("HAMMOND_PROXY_AUTH_AUTO_LINK") == "true",
		AutoProvision: os.Getenv("HAMMOND_PROXY_AUTH_AUTO_PROVISION") == "true",
		Namespace: os.Getenv("HAMMOND_PROXY_AUTH_NAMESPACE"),
		UserHeader: os.Getenv("HAMMOND_PROXY_AUTH_USER_HEADER"),
		EmailHeader: os.Getenv("HAMMOND_PROXY_AUTH_EMAIL_HEADER"),
		LogoutURL: os.Getenv("HAMMOND_PROXY_AUTH_LOGOUT_URL"),
	}
	if !cfg.Enabled {
		return cfg, nil
	}
	if cfg.Namespace == "" { cfg.Namespace = "authelia" }
	if cfg.UserHeader == "" { cfg.UserHeader = "Remote-User" }
	if cfg.EmailHeader == "" { cfg.EmailHeader = "Remote-Email" }
	if !proxyNamespacePattern.MatchString(cfg.Namespace) {
		return cfg, errors.New("invalid proxy identity namespace")
	}
	if !proxyHeaderPattern.MatchString(strings.ToLower(cfg.UserHeader)) ||
		!proxyHeaderPattern.MatchString(strings.ToLower(cfg.EmailHeader)) ||
		strings.EqualFold(cfg.UserHeader, cfg.EmailHeader) {
		return cfg, errors.New("invalid or conflicting proxy identity header names")
	}
	// A fixed canonical HTTPS origin is required for proxy-managed
	// browser authentication. TLS may terminate at the trusted proxy.
	public := strings.TrimRight(os.Getenv("HAMMOND_PUBLIC_URL"), "/")
	u, err := url.Parse(public)
	if err != nil || !httpsEndpoint(public) || u.Path != "" || u.RawQuery != "" || u.ForceQuery ||
		os.Getenv("HAMMOND_INSECURE_HTTP") == "true" {
		return cfg, errors.New("proxy authentication requires HAMMOND_PUBLIC_URL as an HTTPS origin")
	}
	if cfg.LogoutURL != "" && !httpsEndpoint(cfg.LogoutURL) {
		return cfg, errors.New("proxy logout URL must use HTTPS")
	}
	for _, entry := range strings.Split(os.Getenv("HAMMOND_PROXY_AUTH_TRUSTED_PROXIES"), ",") {
		entry = strings.TrimSpace(entry)
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			addr, addrErr := netip.ParseAddr(entry)
			if addrErr != nil || addr.Zone() != "" {
				return cfg, errors.New("trusted proxies must be explicit IP addresses or CIDRs")
			}
			addr = addr.Unmap()
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		if prefix.Bits() == 0 || prefix.Addr().Is4In6() || prefix.Addr().Zone() != "" ||
			prefix.Addr().IsUnspecified() || prefix.Addr().IsMulticast() {
			return cfg, errors.New("invalid or overly broad trusted proxy prefix")
		}
		cfg.Trusted = append(cfg.Trusted, prefix.Masked())
	}
	if len(cfg.Trusted) == 0 {
		return cfg, errors.New("at least one trusted proxy is required")
	}
	return cfg, nil
}

type ProxyAssertion struct {
	Subject, Email string
}

func (cfg ProxyAuthConfig) trustsPeer(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil { return false }
	addr, err := netip.ParseAddr(host)
	if err != nil || addr.Zone() != "" { return false }
	addr = addr.Unmap()
	for _, prefix := range cfg.Trusted {
		if prefix.Contains(addr) { return true }
	}
	return false
}

// A case-insensitive scan also catches duplicate differently cased
// header keys in synthetic or noncanonical requests. Never accept a
// comma-joined list as a single authenticated identity.
func proxyHeader(h http.Header, name string) (string, bool, error) {
	var values []string
	present := false
	for key, entries := range h {
		if strings.EqualFold(key, name) {
			present = true
			values = append(values, entries...)
		}
	}
	if !present { return "", false, nil }
	if len(values) != 1 || strings.Contains(values[0], ",") ||
		!utf8.ValidString(values[0]) || strings.IndexFunc(values[0], unicode.IsControl) >= 0 {
		return "", true, ErrProxyAssertion
	}
	return strings.TrimSpace(values[0]), true, nil
}

func canonicalExternalEmail(value string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(value))
	parsed, err := mail.ParseAddress(email)
	return email, err == nil && parsed.Address == email && len(email) <= 254 && strings.Contains(email, "@")
}

// InspectProxyAssertion never uses X-Forwarded-For, Forwarded, X-Real-IP
// or request host to establish trust. No identity is not an identity.
func (cfg ProxyAuthConfig) InspectProxyAssertion(req *http.Request) (ProxyAssertion, bool, error) {
	var assertion ProxyAssertion
	if !cfg.Enabled { return assertion, false, nil }
	username, userPresent, userErr := proxyHeader(req.Header, cfg.UserHeader)
	email, emailPresent, emailErr := proxyHeader(req.Header, cfg.EmailHeader)
	if !userPresent && !emailPresent { return assertion, false, nil }
	if !cfg.trustsPeer(req.RemoteAddr) || userErr != nil || emailErr != nil {
		return assertion, false, ErrProxyAssertion
	}
	if username == "" && email == "" {
		// Some proxies return empty identity fields for ACL bypass.
		return assertion, false, nil
	}
	if username == "" || len(username) > 255 ||
		strings.IndexFunc(username, unicode.IsSpace) >= 0 {
		return assertion, false, ErrProxyAssertion
	}
	if email != "" {
		var valid bool
		email, valid = canonicalExternalEmail(email)
		if !valid { return assertion, false, ErrProxyAssertion }
	}
	return ProxyAssertion{Subject: username, Email: email}, true, nil
}

// ProxyCacheID is a nonsecret consistency marker, not an access token.
// It prevents an already-rendered page from making requests as a
// different external principal if the proxy switches users.
func ProxyCacheID(cfg ProxyAuthConfig, assertion ProxyAssertion, userID string) string {
	return "proxy_" + credentialDigest(cfg.Namespace + "\x00" + assertion.Subject + "\x00" + userID)
}

func currentProxyUser(tx *gorm.DB, cfg ProxyAuthConfig, assertion ProxyAssertion) (db.User, error) {
	var user db.User
	var identity db.ProxyIdentity
	if err := tx.Where("namespace = ? AND subject = ?", cfg.Namespace, assertion.Subject).Take(&identity).Error; err != nil {
		return user, err
	}
	if err := activeUserQuery(tx.Model(&db.User{})).Where("users.id = ?", identity.UserID).Take(&user).Error; err != nil {
		// Distinguish a known binding to an unavailable user from an
		// unknown identity. Never re-enroll a disabled/deleted account.
		return db.User{}, ErrProxyAccount
	}
	return user, nil
}

func insertProxyBinding(tx *gorm.DB, cfg ProxyAuthConfig, assertion ProxyAssertion, userID string) error {
	var count int64
	if err := tx.Model(&db.ProxyIdentity{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 { return ErrProxyLinkConflict }
	return tx.Create(&db.ProxyIdentity{Namespace: cfg.Namespace, Subject: assertion.Subject, UserID: userID}).Error
}

// ResolveProxyAccount is called on every authenticated API request.
// Only the CSRF-protected browser-session exchange may create a binding
// or provision a user. Existing identity lookup is read-only.
func ResolveProxyAccount(cfg ProxyAuthConfig, assertion ProxyAssertion, allowEnrollment bool) (db.User, error) {
	var user db.User
	if !cfg.Enabled || assertion.Subject == "" { return user, ErrProxyAssertion }
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		user, err = currentProxyUser(tx, cfg, assertion)
		if err == nil { return nil }
		if !errors.Is(err, gorm.ErrRecordNotFound) { return err }
		if !allowEnrollment || (!cfg.AutoLink && !cfg.AutoProvision) { return ErrProxyLinkRequired }
		email, valid := canonicalExternalEmail(assertion.Email)
		if !valid { return ErrProxyLinkRequired }
		var count int64
		if err := activeUserQuery(tx.Model(&db.User{})).Where("users.role = ?", db.ADMIN).Count(&count).Error; err != nil || count == 0 {
			return ErrProxyAccount
		}
		var matches []db.User
		if err := tx.Where("lower(trim(email)) = ?", email).Limit(2).Find(&matches).Error; err != nil { return err }
		if len(matches) > 1 { return ErrProxyLinkConflict }
		if len(matches) == 1 {
			if !cfg.AutoLink { return ErrProxyLinkRequired }
			if err := activeUserQuery(tx.Model(&db.User{})).Where("users.id = ?", matches[0].ID).Take(&user).Error; err != nil {
				return ErrProxyAccount
			}
			return insertProxyBinding(tx, cfg, assertion, user.ID)
		}
		if !cfg.AutoProvision { return ErrProxyLinkRequired }
		var setting db.Setting
		if err := tx.First(&setting).Error; err != nil { return err }
		user = db.User{
			Email: email, Name: assertion.Subject, Role: db.USER, Currency: setting.Currency,
			DistanceUnit: setting.DistanceUnit, DateFormat: "MM/dd/yyyy",
		}
		if err := tx.Omit(clause.Associations).Create(&user).Error; err != nil { return err }
		return insertProxyBinding(tx, cfg, assertion, user.ID)
	})
	return user, err
}

// Manual linking proves both identities: a trusted asserted username
// and a freshly verified local password. It never issues a local
// bearer session or changes a previous binding.
func LinkProxyAccount(cfg ProxyAuthConfig, assertion ProxyAssertion, verified db.User) (db.User, error) {
	var user db.User
	if !cfg.Enabled || assertion.Subject == "" || verified.ID == "" || verified.Password == "" {
		return user, ErrProxyAssertion
	}
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		if err := activeUserQuery(tx.Model(&db.User{})).Where("users.id = ? AND users.password = ?", verified.ID, verified.Password).Take(&user).Error; err != nil {
			return ErrProxyAccount
		}
		existing, err := currentProxyUser(tx, cfg, assertion)
		if err == nil {
			if existing.ID != user.ID { return ErrProxyLinkConflict }
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) { return err }
		return insertProxyBinding(tx, cfg, assertion, user.ID)
	})
	return user, err
}
