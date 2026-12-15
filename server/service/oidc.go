package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"hammond/db"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrOIDCUnavailable = errors.New("OIDC unavailable")
	ErrOIDCInvalid = errors.New("OIDC authentication failed")
	ErrOIDCLinkRequired = errors.New("OIDC identity is not linked to a local account")
	ErrOIDCLinkConflict = errors.New("OIDC identity cannot be linked to this account")
)

type OIDCConfig struct {
	Issuer, ClientID, ClientSecret, PublicURL, Label string
	AutoLink, AutoProvision bool
	AuthStyle oauth2.AuthStyle
}

func httpsEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" &&
		u.User == nil && u.Fragment == "" && u.Opaque == ""
}

func LoadOIDCConfig() (OIDCConfig, error) {
	cfg := OIDCConfig{
		Issuer: os.Getenv("HAMMOND_OIDC_ISSUER"),
		ClientID: os.Getenv("HAMMOND_OIDC_CLIENT_ID"),
		ClientSecret: os.Getenv("HAMMOND_OIDC_CLIENT_SECRET"),
		PublicURL: strings.TrimRight(os.Getenv("HAMMOND_PUBLIC_URL"), "/"),
		Label: os.Getenv("HAMMOND_OIDC_LABEL"),
		AutoLink: os.Getenv("HAMMOND_OIDC_AUTO_LINK") == "true",
		AutoProvision: os.Getenv("HAMMOND_OIDC_AUTO_PROVISION") == "true",
		AuthStyle: oauth2.AuthStyleInHeader,
	}
	if cfg.Label == "" {
		cfg.Label = "Authelia"
	}
	switch os.Getenv("HAMMOND_OIDC_TOKEN_AUTH_METHOD") {
	case "", "client_secret_basic":
	case "client_secret_post":
		cfg.AuthStyle = oauth2.AuthStyleInParams
	default:
		return cfg, ErrOIDCUnavailable
	}
	if os.Getenv("HAMMOND_OIDC_ENABLED") != "true" || os.Getenv("HAMMOND_INSECURE_HTTP") == "true" {
		return cfg, ErrOIDCUnavailable
	}
	public, err := url.Parse(cfg.PublicURL)
	issuer, issuerErr := url.Parse(cfg.Issuer)
	if err != nil || issuerErr != nil || !httpsEndpoint(cfg.PublicURL) || !httpsEndpoint(cfg.Issuer) ||
		public.Path != "" || public.RawQuery != "" || public.ForceQuery || issuer.RawQuery != "" || issuer.ForceQuery ||
		cfg.ClientID == "" || cfg.ClientSecret == "" || len(cfg.Issuer) > 512 {
		return cfg, ErrOIDCUnavailable
	}
	return cfg, nil
}

func (cfg OIDCConfig) RedirectURL() string {
	return cfg.PublicURL + "/api/auth/oidc/callback"
}

type OIDCClient struct {
	Config OIDCConfig
	HTTPClient *http.Client
}

func NewOIDCClient(cfg OIDCConfig) *OIDCClient {
	return &OIDCClient{Config: cfg, HTTPClient: &http.Client{
		Timeout: 15*time.Second,
		// Discovery and token/JWKS requests must not follow downgrade or
		// cross-origin redirects, which could forward client credentials.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host || req.URL.User != nil {
				return errors.New("unexpected OIDC redirect")
			}
			return nil
		},
	}}
}

type oidcProvider struct {
	provider *oidc.Provider
	oauth oauth2.Config
	ctx context.Context
}

func (client *OIDCClient) discover(ctx context.Context) (*oidcProvider, error) {
	ctx = oidc.ClientContext(ctx, client.HTTPClient)
	p, err := oidc.NewProvider(ctx, client.Config.Issuer)
	if err != nil {
		return nil, ErrOIDCUnavailable
	}
	endpoint := p.Endpoint()
	var metadata struct {
		JWKSURI string `json:"jwks_uri"`
		UserInfoEndpoint string `json:"userinfo_endpoint"`
	}
	if err := p.Claims(&metadata); err != nil || !httpsEndpoint(endpoint.AuthURL) ||
		!httpsEndpoint(endpoint.TokenURL) || !httpsEndpoint(metadata.JWKSURI) ||
		(metadata.UserInfoEndpoint != "" && !httpsEndpoint(metadata.UserInfoEndpoint)) {
		return nil, ErrOIDCUnavailable
	}
	endpoint.AuthStyle = client.Config.AuthStyle
	return &oidcProvider{provider: p, ctx: ctx, oauth: oauth2.Config{
		ClientID: client.Config.ClientID, ClientSecret: client.Config.ClientSecret,
		RedirectURL: client.Config.RedirectURL(), Endpoint: endpoint,
		Scopes: []string{oidc.ScopeOpenID, "profile", "email"},
	}}, nil
}

func (client *OIDCClient) AuthorizationURL(ctx context.Context, state, nonce, verifier string, link bool) (string, error) {
	p, err := client.discover(ctx)
	if err != nil {
		return "", err
	}
	opts := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
	if link {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "login"))
	}
	return p.oauth.AuthCodeURL(state, opts...), nil
}

type OIDCClaims struct {
	Issuer, Subject, Email, Name string
	EmailVerified bool
}

func (client *OIDCClient) Exchange(ctx context.Context, code, verifier, nonce string) (OIDCClaims, error) {
	var result OIDCClaims
	p, err := client.discover(ctx)
	if err != nil {
		return result, err
	}
	token, err := p.oauth.Exchange(p.ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return result, ErrOIDCInvalid
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return result, ErrOIDCInvalid
	}
	// Authelia defaults to RS256. Explicitly restrict asymmetric
	// algorithms; do not trust arbitrary algorithms in provider metadata.
	id, err := p.provider.Verifier(&oidc.Config{
		ClientID: client.Config.ClientID,
		SupportedSigningAlgs: []string{oidc.RS256, oidc.RS384, oidc.RS512, oidc.ES256, oidc.ES384, oidc.ES512, oidc.PS256, oidc.PS384, oidc.PS512},
	}).Verify(p.ctx, raw)
	if err != nil || id.Subject == "" || len(id.Subject) > 255 ||
		subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(nonce)) != 1 ||
		id.IssuedAt.IsZero() || id.IssuedAt.After(time.Now().Add(time.Minute)) {
		return result, ErrOIDCInvalid
	}
	var claims struct {
		Email string `json:"email"`
		EmailVerified bool `json:"email_verified"`
		Name string `json:"name"`
		AuthorizedParty string `json:"azp"`
	}
	if err := id.Claims(&claims); err != nil ||
		(claims.AuthorizedParty != "" && claims.AuthorizedParty != client.Config.ClientID) ||
		(len(id.Audience) > 1 && claims.AuthorizedParty != client.Config.ClientID) {
		return result, ErrOIDCInvalid
	}
	if id.AccessTokenHash != "" && id.VerifyAccessToken(token.AccessToken) != nil {
		return result, ErrOIDCInvalid
	}
	result = OIDCClaims{
		Issuer: id.Issuer, Subject: id.Subject, Email: claims.Email,
		EmailVerified: claims.EmailVerified, Name: claims.Name,
	}
	// Authelia may return email only from UserInfo. Never accept claims
	// from a UserInfo response for a different subject.
	if (client.Config.AutoLink || client.Config.AutoProvision) && (!result.EmailVerified || result.Email == "") {
		if info, err := p.provider.UserInfo(p.ctx, oauth2.StaticTokenSource(token)); err == nil {
			if info.Subject != result.Subject {
				return OIDCClaims{}, ErrOIDCInvalid
			}
			result.Email, result.EmailVerified = info.Email, info.EmailVerified
			var profile struct { Name string `json:"name"` }
			if info.Claims(&profile) == nil && result.Name == "" {
				result.Name = profile.Name
			}
		}
	}
	return result, nil
}

func RandomOIDCValue() (string, error) {
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data[:]), nil
}

func OIDCFlowDigest(value string) string {
	return credentialDigest(value)
}

func SaveOIDCFlow(flow db.OIDCFlow) error {
	return db.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("julianday(expires_at) <= julianday(?) OR browser_digest = ?", time.Now().UTC(), flow.BrowserDigest).Delete(&db.OIDCFlow{}).Error; err != nil {
			return err
		}
		return tx.Create(&flow).Error
	})
}

func ConsumeOIDCFlow(state, browser string) (db.OIDCFlow, error) {
	var flow db.OIDCFlow
	if len(state) != 43 || len(browser) != 43 {
		return flow, ErrOIDCInvalid
	}
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		query := tx.Where("state_digest = ? AND browser_digest = ? AND julianday(expires_at) > julianday(?)",
			credentialDigest(state), credentialDigest(browser), time.Now().UTC())
		if err := query.Take(&flow).Error; err != nil {
			return ErrOIDCInvalid
		}
		deleted := tx.Where("state_digest = ? AND browser_digest = ?", flow.StateDigest, flow.BrowserDigest).Delete(&db.OIDCFlow{})
		if deleted.Error != nil || deleted.RowsAffected != 1 {
			return ErrOIDCInvalid
		}
		return nil
	})
	return flow, err
}

// Verify the refresh credential and user binding without issuing a grant.
func activeLinkSession(tx *gorm.DB, refresh, userID string) (db.User, error) {
	var user db.User
	digest, ok := typedDigest(refresh, refreshPrefix)
	if !ok {
		return user, ErrOIDCInvalid
	}
	err := activeUserQuery(tx.Model(&db.User{})).Select("users.*").
		Joins("JOIN auth_sessions ON auth_sessions.user_id = users.id").
		Where("users.id = ? AND auth_sessions.digest = ? AND julianday(auth_sessions.expires_at) > julianday(?)", userID, digest, time.Now().UTC()).
		Take(&user).Error
	if err != nil {
		return db.User{}, ErrOIDCInvalid
	}
	return user, nil
}

func AuthorizeOIDCLink(userID, refresh, password string) error {
	user, err := activeLinkSession(db.DB, refresh, userID)
	if err != nil || user.CheckPassword(password) != nil {
		return ErrOIDCInvalid
	}
	return nil
}

func OIDCLinkStatus(issuer string, user db.User) (bool, bool, error) {
	var count int64
	err := db.DB.Model(&db.OIDCIdentity{}).Where("issuer = ? AND user_id = ?", issuer, user.ID).Count(&count).Error
	return count != 0, user.Password != "", err
}

func LinkOIDCAccount(claims OIDCClaims, userID, refresh string) error {
	if claims.Issuer == "" || claims.Subject == "" {
		return ErrOIDCInvalid
	}
	return db.DB.Transaction(func(tx *gorm.DB) error {
		user, err := activeLinkSession(tx, refresh, userID)
		if err != nil || user.Password == "" {
			return ErrOIDCInvalid
		}
		var identity db.OIDCIdentity
		err = tx.Where("issuer = ? AND subject = ?", claims.Issuer, claims.Subject).Take(&identity).Error
		if err == nil {
			if identity.UserID == userID {
				return nil
			}
			return ErrOIDCLinkConflict
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		identity = db.OIDCIdentity{Issuer: claims.Issuer, Subject: claims.Subject, UserID: userID}
		if err := tx.Create(&identity).Error; err != nil {
			return ErrOIDCLinkConflict
		}
		return nil
	})
}

func ResolveOIDCAccount(claims OIDCClaims, autoLink, provision bool) (db.User, error) {
	var user db.User
	if claims.Issuer == "" || claims.Subject == "" {
		return user, ErrOIDCInvalid
	}
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		var identity db.OIDCIdentity
		err := tx.Where("issuer = ? AND subject = ?", claims.Issuer, claims.Subject).Take(&identity).Error
		if err == nil {
			if err := activeUserQuery(tx.Model(&db.User{})).Where("users.id = ?", identity.UserID).Take(&user).Error; err != nil {
				return ErrOIDCInvalid
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if (!autoLink && !provision) || !claims.EmailVerified {
			return ErrOIDCLinkRequired
		}
		email := strings.ToLower(strings.TrimSpace(claims.Email))
		parsed, err := mail.ParseAddress(email)
		if err != nil || parsed.Address != email || len(email) > 254 || !strings.Contains(email, "@") {
			return ErrOIDCLinkRequired
		}
		var count int64
		// Bootstrap remains local-only. Email is considered only once,
		// after the issuer/subject lookup fails and an administrator has
		// explicitly enabled the relevant policy.
		if err := activeUserQuery(tx.Model(&db.User{})).Where("users.role = ?", db.ADMIN).Count(&count).Error; err != nil || count == 0 {
			return ErrOIDCUnavailable
		}
		// Include disabled and deleted accounts in the ambiguity check.
		// Never provision a new user over a reserved historical email.
		var matches []db.User
		if err := tx.Where("lower(trim(email)) = ?", email).Limit(2).Find(&matches).Error; err != nil {
			return err
		}
		if len(matches) > 1 {
			return ErrOIDCLinkConflict
		}
		if len(matches) == 1 {
			if !autoLink {
				return ErrOIDCLinkRequired
			}
			if err := activeUserQuery(tx.Model(&db.User{})).Where("users.id = ?", matches[0].ID).Take(&user).Error; err != nil {
				return ErrOIDCInvalid
			}
			// Never automatically replace an existing identity, including
			// one from a previous issuer. A changed provider identity
			// requires deliberate local-password-based recovery.
			if err := tx.Model(&db.OIDCIdentity{}).Where("user_id = ?", user.ID).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return ErrOIDCLinkConflict
			}
			// Preserve the local user row, role, password and relationships.
			// Both account lookup and link creation are transactional.
			return tx.Create(&db.OIDCIdentity{Issuer: claims.Issuer, Subject: claims.Subject, UserID: user.ID}).Error
		}
		if !provision {
			return ErrOIDCLinkRequired
		}
		var setting db.Setting
		if err := tx.First(&setting).Error; err != nil {
			return err
		}
		name := strings.TrimSpace(claims.Name)
		if name == "" || len(name) > 200 {
			name = email
		}
		user = db.User{Email: email, Name: name, Role: db.USER, Currency: setting.Currency,
			DistanceUnit: setting.DistanceUnit, DateFormat: "MM/dd/yyyy"}
		// Empty password is intentionally unusable for local password auth.
		if err := tx.Omit(clause.Associations).Create(&user).Error; err != nil {
			return ErrOIDCLinkConflict
		}
		return tx.Create(&db.OIDCIdentity{Issuer: claims.Issuer, Subject: claims.Subject, UserID: user.ID}).Error
	})
	return user, err
}
