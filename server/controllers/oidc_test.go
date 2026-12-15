package controllers

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"hammond/db"
	"hammond/internal/testfixture"
	"hammond/service"

	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
)

type mockOIDC struct {
	server *httptest.Server
	key *rsa.PrivateKey
	nonce, challenge, subject, email, name, fault string
	verified bool
	exchanges int
}

func newMockOIDC(t *testing.T) *mockOIDC {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil { t.Fatal(err) }
	p := &mockOIDC{key: key, subject: "provider-admin-subject", email: testfixture.AdminEmail, name: "OIDC Admin", verified: true}
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, body any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(body); err != nil { t.Error(err) }
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		if p.fault == "discovery" { w.WriteHeader(503); return }
		issuer := p.server.URL
		write(w, map[string]any{
			"issuer": issuer, "authorization_endpoint": issuer+"/authorize", "token_endpoint": issuer+"/token",
			"jwks_uri": issuer+"/jwks", "userinfo_endpoint": issuer+"/userinfo",
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
			"code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		encode := base64.RawURLEncoding.EncodeToString
		write(w, map[string]any{"keys": []map[string]any{{
			"kty":"RSA", "kid":"test-rsa", "alg":"RS256", "use":"sig",
			"n":encode(key.N.Bytes()), "e":encode(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		subject := p.subject
		if p.fault == "userinfo-subject" { subject = "wrong-subject" }
		write(w, map[string]any{"sub":subject, "email":p.email, "email_verified":p.verified, "name":p.name})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		p.exchanges++
		if p.fault == "token" { w.WriteHeader(503); return }
		if err := r.ParseForm(); err != nil { w.WriteHeader(400); return }
		client, secret, ok := r.BasicAuth()
		if !ok || client != "hammond" || secret != "test-client-secret" ||
			r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("code") != "provider-code" ||
			r.Form.Get("redirect_uri") != "https://hammond.example.test/api/auth/oidc/callback" ||
			oauth2.S256ChallengeFromVerifier(r.Form.Get("code_verifier")) != p.challenge {
			w.WriteHeader(400)
			return
		}
		now := time.Now()
		claims := map[string]any{
			"iss":p.server.URL, "sub":p.subject, "aud":"hammond", "iat":now.Unix(),
			"exp":now.Add(time.Minute).Unix(), "nonce":p.nonce, "name":p.name,
			"email":p.email, "email_verified":p.verified,
			"groups":[]string{"admins"}, "role":"ADMIN",
		}
		switch p.fault {
		case "nonce": claims["nonce"] = "wrong"
		case "audience": claims["aud"] = "different-client"
		case "issuer": claims["iss"] = "https://other.example.test"
		case "expired": claims["exp"] = now.Add(-time.Minute).Unix()
		case "future": claims["iat"] = now.Add(10*time.Minute).Unix()
		case "azp": claims["aud"], claims["azp"] = []string{"hammond", "other"}, "other"
		case "userinfo-subject", "userinfo-email": delete(claims, "email"); delete(claims, "email_verified")
		}
		raw, err := json.Marshal(claims)
		if err != nil { t.Error(err); w.WriteHeader(500); return }
		encode := base64.RawURLEncoding.EncodeToString
		message := encode([]byte(`{"alg":"RS256","kid":"test-rsa","typ":"JWT"}`))+"."+encode(raw)
		digest := sha256.Sum256([]byte(message))
		sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		if err != nil { t.Error(err); w.WriteHeader(500); return }
		if p.fault == "signature" { sig[0] ^= 1 }
		write(w, map[string]any{"access_token":"provider-access", "token_type":"Bearer", "expires_in":60,
			"id_token":message+"."+encode(sig)})
	})
	p.server = httptest.NewTLSServer(mux)
	t.Cleanup(p.server.Close)
	return p
}

func TestOIDCCodeFlowAndAccountLinking(t *testing.T) {
	t.Setenv("CONFIG", t.TempDir())
	t.Setenv("HAMMOND_PUBLIC_URL", "https://hammond.example.test")
	t.Setenv("HAMMOND_INSECURE_HTTP", "")
	conn, err := db.Init()
	if err != nil { t.Fatal(err) }
	sqlDB, err := conn.DB()
	if err != nil { t.Fatal(err) }
	t.Cleanup(func(){ sqlDB.Close() })
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	fixture, err := testfixture.Seed(t.TempDir())
	if err != nil { t.Fatal(err) }
	p := newMockOIDC(t)
	client := &service.OIDCClient{
		Config: service.OIDCConfig{Issuer:p.server.URL, PublicURL:"https://hammond.example.test",
			ClientID:"hammond", ClientSecret:"test-client-secret", Label:"Authelia", AuthStyle:oauth2.AuthStyleInHeader},
		HTTPClient:p.server.Client(),
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api := router.Group("/api")
	api.POST("/auth/browser/login", browserLogin)
	api.POST("/auth/browser/session", browserSession)
	api.POST("/auth/browser/logout", browserLogout)
	registerOIDCRoutesWithClient(api, func() (*service.OIDCClient,error){ return client,nil })
	api.GET("/me", AuthMiddleware(true), me)

	type jar map[string]*http.Cookie
	call := func(j jar, method, path string, body any, want int) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "https://hammond.example.test/api"+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Hammond-CSRF", "1")
		req.Header.Set("Origin", "https://hammond.example.test")
		for _, c := range j { req.AddCookie(c) }
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want { t.Fatalf("%s %s: got %d want %d: %s", method,path,w.Code,want,w.Body.String()) }
		for _, c := range w.Result().Cookies() {
			if c.MaxAge < 0 { delete(j,c.Name) } else { j[c.Name] = c }
		}
		return w
	}
	start := func(j jar, path string, body any) string {
		t.Helper()
		w := call(j,"POST",path,body,200)
		var result struct { URL string `json:"url"` }
		if err := json.Unmarshal(w.Body.Bytes(),&result); err != nil { t.Fatal(err) }
		target, err := url.Parse(result.URL)
		if err != nil { t.Fatal(err) }
		q := target.Query()
		p.nonce,p.challenge = q.Get("nonce"),q.Get("code_challenge")
		if target.Scheme != "https" || target.Path != "/authorize" ||
			q.Get("response_type") != "code" || q.Get("client_id") != "hammond" ||
			q.Get("redirect_uri") != client.Config.RedirectURL() || q.Get("code_challenge_method") != "S256" ||
			len(p.nonce)!=43 || len(p.challenge)!=43 || len(q.Get("state"))!=43 {
			t.Fatal("invalid authorization request")
		}
		if strings.Contains(path,"link") && q.Get("prompt")!="login" { t.Fatal("missing link reauthentication prompt") }
		if cookie := j[flowCookieName()]; cookie==nil || !cookie.HttpOnly || !cookie.Secure { t.Fatal("missing secure flow cookie") }
		return q.Get("state")
	}
	callback := func(j jar, state, expected string) {
		t.Helper()
		w := call(j,"GET","/auth/oidc/callback?code=provider-code&state="+url.QueryEscape(state),nil,303)
		if w.Header().Get("Location")!=expected { t.Fatalf("callback got %q want %q",w.Header().Get("Location"),expected) }
	}
	credentials := func(email string) map[string]string { return map[string]string{"email":email,"password":testfixture.Password} }
	admin := jar{}
	loginFailure := "/login?oidcError=1"

	// A pending flow is canceled by logout, even if its former browser
	// cookie is subsequently restored. No token exchange is permitted.
	canceled := start(admin,"/auth/oidc/start",map[string]string{})
	oldFlow := jar{flowCookieName():admin[flowCookieName()]}
	beforeCancel := p.exchanges
	call(admin,"POST","/auth/browser/logout",nil,204)
	callback(oldFlow,canceled,loginFailure)
	if p.exchanges != beforeCancel { t.Fatal("canceled flow contacted provider") }

	// Disabled provisioning and a verified email matching a local user
	// must both fail without an explicit issuer/subject link.
	state := start(admin,"/auth/oidc/start",map[string]string{"returnTo":"/settings?example=1"})
	callback(admin,state,loginFailure)
	client.Config.AutoProvision=true
	state=start(admin,"/auth/oidc/start",map[string]string{})
	callback(admin,state,loginFailure)
	call(admin,"GET","/me",nil,401)
	call(admin,"POST","/auth/browser/login",credentials(testfixture.AdminEmail),200)
	call(admin,"POST","/auth/oidc/link/start",map[string]string{"password":"wrong-password"},403)
	state=start(admin,"/auth/oidc/link/start",map[string]string{"password":testfixture.Password})
	before:=p.exchanges
	callback(jar{},state,loginFailure) // stolen state alone is insufficient
	if p.exchanges!=before { t.Fatal("unbound callback contacted provider") }
	callback(admin,state,"/settings?oidcLinked=1")
	callback(admin,state,loginFailure) // flow is one-use
	var link db.OIDCIdentity
	if err:=db.DB.Where("issuer = ? AND subject = ?",p.server.URL,p.subject).Take(&link).Error;err!=nil || link.UserID!=fixture.Admin.ID {
		t.Fatal("local account was not linked",err)
	}
	call(admin,"POST","/auth/browser/logout",nil,204)
	// Identity is the issuer/subject, not a mutable email claim.
	p.email="changed@example.test"
	p.verified=false
	client.Config.AutoProvision=false
	state=start(admin,"/auth/oidc/start",map[string]string{"returnTo":"/settings?example=1"})
	callback(admin,state,"/settings?example=1")
	w:=call(admin,"GET","/me",nil,200)
	var user db.User
	if err:=json.Unmarshal(w.Body.Bytes(),&user);err!=nil || user.ID!=fixture.Admin.ID || user.Role!=db.ADMIN || user.Email!=testfixture.AdminEmail || len(user.Vehicles)!=1 {
		t.Fatal("linked account or permissions changed",err)
	}
	call(admin,"POST","/auth/browser/logout",nil,204)

	driver:=jar{}
	call(driver,"POST","/auth/browser/login",credentials(testfixture.DriverEmail),200)
	state=start(driver,"/auth/oidc/link/start",map[string]string{"password":testfixture.Password})
	callback(driver,state,"/settings?oidcError=1")
	call(driver,"POST","/auth/browser/logout",nil,204)

	// Auto-link is independent of provisioning. Test the existing driver
	// via UserInfo, where Authelia supplies email claims by default.
	client.Config.AutoLink=true
	client.Config.AutoProvision=false
	p.subject="provider-driver-subject"
	p.email=strings.ToUpper(testfixture.DriverEmail)
	p.verified=false
	state=start(driver,"/auth/oidc/start",map[string]string{})
	callback(driver,state,loginFailure)
	p.verified=true
	p.fault="userinfo-subject"
	state=start(driver,"/auth/oidc/start",map[string]string{})
	callback(driver,state,loginFailure)
	p.fault="userinfo-email"
	state=start(driver,"/auth/oidc/start",map[string]string{"returnTo":"/settings"})
	callback(driver,state,"/settings")
	w=call(driver,"GET","/me",nil,200)
	if err:=json.Unmarshal(w.Body.Bytes(),&user);err!=nil || user.ID!=fixture.Driver.ID || user.Role!=db.USER || user.Email!=testfixture.DriverEmail || len(user.Vehicles)!=2 {
		t.Fatal("auto-link did not preserve driver identity and access",err)
	}
	var storedDriver db.User
	if err:=db.DB.Where("id = ?",fixture.Driver.ID).Take(&storedDriver).Error;err!=nil || storedDriver.CheckPassword(testfixture.Password)!=nil {
		t.Fatal("auto-link changed local password",err)
	}
	call(driver,"POST","/auth/browser/logout",nil,204)
	p.fault=""
	p.subject="different-provider-driver"
	state=start(driver,"/auth/oidc/start",map[string]string{})
	callback(driver,state,loginFailure)
	// Existing binding survives disabling the auto-link policy and
	// provider email changes; it never follows the new email.
	p.subject="provider-driver-subject"
	p.email=testfixture.AdminEmail
	p.verified=false
	client.Config.AutoLink=false
	state=start(driver,"/auth/oidc/start",map[string]string{})
	callback(driver,state,"/")
	w=call(driver,"GET","/me",nil,200)
	if err:=json.Unmarshal(w.Body.Bytes(),&user);err!=nil || user.ID!=fixture.Driver.ID || user.Role!=db.USER {
		t.Fatal("bound identity followed changed email",err)
	}
	call(driver,"POST","/auth/browser/logout",nil,204)

	// Exercise the real token verifier against signed but invalid
	// claims, signatures, provider errors, and expiring flow state.
	p.subject="new-provider-subject"
	p.email="new-user@example.test"
	p.verified=true
	client.Config.AutoProvision=true
	for _,fault:=range []string{"nonce","audience","issuer","expired","future","azp","signature","token","userinfo-subject"} {
		p.fault=fault
		state=start(admin,"/auth/oidc/start",map[string]string{})
		callback(admin,state,loginFailure)
		call(admin,"GET","/me",nil,401)
	}
	p.fault="discovery"
	call(admin,"POST","/auth/oidc/start",map[string]string{},503)
	call(admin,"POST","/auth/browser/login",credentials(testfixture.AdminEmail),200)
	call(admin,"POST","/auth/browser/logout",nil,204)
	p.fault=""
	state=start(admin,"/auth/oidc/start",map[string]string{})
	if err:=db.DB.Model(&db.OIDCFlow{}).Where("state_digest = ?",service.OIDCFlowDigest(state)).Update("expires_at",time.Now().Add(-time.Minute)).Error;err!=nil { t.Fatal(err) }
	callback(admin,state,loginFailure)
	p.verified=false
	state=start(admin,"/auth/oidc/start",map[string]string{})
	callback(admin,state,loginFailure)
	p.verified=true
	state=start(admin,"/auth/oidc/start",map[string]string{"returnTo":"//evil.example.test"})
	callback(admin,state,"/")
	w=call(admin,"GET","/me",nil,200)
	if err:=json.Unmarshal(w.Body.Bytes(),&user);err!=nil || user.Email!=p.email || user.Role!=db.USER || user.ID==fixture.Admin.ID || user.ID==fixture.Driver.ID || len(user.Vehicles)!=0 {
		t.Fatal("provisioned user received wrong local permissions",err)
	}
	var stored db.User
	if err:=db.DB.Where("id = ?",user.ID).Take(&stored).Error;err!=nil || stored.Password!="" { t.Fatal("provisioned account has unexpected password",err) }
	call(admin,"POST","/auth/browser/logout",nil,204)
	call(admin,"POST","/auth/browser/login",credentials(p.email),403)
	state=start(admin,"/auth/oidc/start",map[string]string{})
	callback(admin,state,"/")
	if err:=db.SetDisabledStatusForUser(stored.ID,true);err!=nil { t.Fatal(err) }
	call(admin,"GET","/me",nil,401)
	state=start(admin,"/auth/oidc/start",map[string]string{})
	callback(admin,state,loginFailure)
	var count int64
	if err:=db.DB.Model(&db.User{}).Count(&count).Error;err!=nil || count!=3 { t.Fatal("unexpected account creation",count,err) }
}

func TestOIDCReturnPath(t *testing.T) {
	for _, bad := range []string{"https://evil.example.test","//evil.example.test","/%2fevil.example.test","/\\evil.example.test","/%5cevil.example.test","/api/auth/oidc/callback","/logout","/login","/initialize","/a\r\nLocation:evil"} {
		if got:=safeOIDCReturn(bad);got!="/" { t.Errorf("unsafe return %q -> %q",bad,got) }
	}
	if got:=safeOIDCReturn("/settings?x=1");got!="/settings?x=1" { t.Fatal(got) }
}

func TestOIDCAutoLinkPolicy(t *testing.T) {
	t.Setenv("CONFIG", t.TempDir())
	t.Setenv("HAMMOND_PUBLIC_URL", "https://hammond.example.test")
	t.Setenv("HAMMOND_OIDC_ISSUER", "https://auth.example.test")
	t.Setenv("HAMMOND_OIDC_CLIENT_ID", "hammond")
	t.Setenv("HAMMOND_OIDC_CLIENT_SECRET", "test-only-secret")
	t.Setenv("HAMMOND_OIDC_ENABLED", "true")
	t.Setenv("HAMMOND_INSECURE_HTTP", "")
	t.Setenv("HAMMOND_OIDC_AUTO_LINK", "")
	t.Setenv("HAMMOND_OIDC_AUTO_PROVISION", "")
	cfg,err:=service.LoadOIDCConfig()
	if err!=nil || cfg.AutoLink || cfg.AutoProvision { t.Fatal("automatic policies must default to disabled",err) }
	t.Setenv("HAMMOND_OIDC_AUTO_LINK", "true")
	cfg,err=service.LoadOIDCConfig()
	if err!=nil || !cfg.AutoLink || cfg.AutoProvision { t.Fatal("auto-link must be independent of provisioning",err) }

	conn,err:=db.Init()
	if err!=nil { t.Fatal(err) }
	sqlDB,err:=conn.DB()
	if err!=nil { t.Fatal(err) }
	t.Cleanup(func(){sqlDB.Close()})
	if err:=db.Migrate();err!=nil { t.Fatal(err) }
	claims:=service.OIDCClaims{Issuer:cfg.Issuer,Subject:"admin-subject",Email:testfixture.AdminEmail,EmailVerified:true}
	if _,err:=service.ResolveOIDCAccount(claims,true,true);err==nil { t.Fatal("OIDC allowed bootstrap") }
	fixture,err:=testfixture.Seed(t.TempDir())
	if err!=nil { t.Fatal(err) }
	reject:=func(c service.OIDCClaims,link,provision bool){
		t.Helper()
		if _,err:=service.ResolveOIDCAccount(c,link,provision);err==nil { t.Fatalf("unexpected account resolution: %+v",c) }
	}
	reject(claims,false,false)
	reject(claims,false,true)
	unverified:=claims
	unverified.EmailVerified=false
	reject(unverified,true,true)
	missing:=claims
	missing.Email="not-a-local-user@example.test"
	reject(missing,true,false)

	// Case variants and historical accounts must not create ambiguity
	// or allow a rejected match to fall through to auto-provisioning.
	duplicate:=db.User{Email:strings.ToUpper(testfixture.AdminEmail),Name:"Duplicate email",Role:db.USER}
	if err:=db.DB.Create(&duplicate).Error;err!=nil { t.Fatal(err) }
	reject(claims,true,true)
	if err:=db.DB.Model(&db.User{}).Where("id = ?",duplicate.ID).Update("deleted_at",time.Now()).Error;err!=nil { t.Fatal(err) }
	reject(claims,true,true)
	if err:=db.DB.Unscoped().Delete(&duplicate).Error;err!=nil { t.Fatal(err) }

	driverClaims:=claims
	driverClaims.Subject="driver-subject"
	driverClaims.Email=testfixture.DriverEmail
	if err:=db.SetDisabledStatusForUser(fixture.Driver.ID,true);err!=nil { t.Fatal(err) }
	reject(driverClaims,true,true)
	if err:=db.SetDisabledStatusForUser(fixture.Driver.ID,false);err!=nil { t.Fatal(err) }
	if err:=db.DB.Model(&db.User{}).Where("id = ?",fixture.Driver.ID).Update("deleted_at",time.Now()).Error;err!=nil { t.Fatal(err) }
	reject(driverClaims,true,true)
	if err:=db.DB.Model(&db.User{}).Where("id = ?",fixture.Driver.ID).Update("deleted_at",nil).Error;err!=nil { t.Fatal(err) }

	var before db.User
	if err:=db.DB.Where("id = ?",fixture.Admin.ID).Take(&before).Error;err!=nil { t.Fatal(err) }
	claims.Email=" "+strings.ToUpper(claims.Email)+" "
	user,err:=service.ResolveOIDCAccount(claims,true,false)
	if err!=nil || user.ID!=before.ID || user.Role!=db.ADMIN || user.Password!=before.Password ||
		user.Email!=before.Email || user.Name!=before.Name || user.Currency!=before.Currency ||
		user.DistanceUnit!=before.DistanceUnit || user.DateFormat!=before.DateFormat ||
		user.FuelEconomyFormat!=before.FuelEconomyFormat {
		t.Fatal("auto-link changed existing local account",err)
	}
	// A second identity for the same or a new issuer cannot take over.
	replacement:=claims
	replacement.Subject="different-subject"
	reject(replacement,true,true)
	replacement.Issuer="https://different-issuer.example.test"
	reject(replacement,true,true)
	// A bound subject is authoritative even with a changed/unverified
	// email and both automatic policies subsequently disabled.
	claims.Email=testfixture.DriverEmail
	claims.EmailVerified=false
	resolved,err:=service.ResolveOIDCAccount(claims,false,false)
	if err!=nil || resolved.ID!=before.ID { t.Fatal("existing subject changed account",err) }
	var users,links int64
	if err:=db.DB.Model(&db.User{}).Count(&users).Error;err!=nil || users!=2 { t.Fatal("unexpected user count",users,err) }
	if err:=db.DB.Model(&db.OIDCIdentity{}).Count(&links).Error;err!=nil || links!=1 { t.Fatal("unexpected identity count",links,err) }
}
