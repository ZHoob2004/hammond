package controllers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hammond/db"
	"hammond/internal/testfixture"
)

func TestTrustedProxyAuthentication(t *testing.T) {
	t.Setenv("HAMMOND_PUBLIC_URL", "https://hammond.example.test")
	t.Setenv("HAMMOND_INSECURE_HTTP", "")
	t.Setenv("HAMMOND_PROXY_AUTH_ENABLED", "")
	t.Setenv("HAMMOND_PROXY_AUTH_NAMESPACE", "authelia")
	t.Setenv("HAMMOND_PROXY_AUTH_TRUSTED_PROXIES", "192.0.2.10/32")
	t.Setenv("HAMMOND_PROXY_AUTH_USER_HEADER", "")
	t.Setenv("HAMMOND_PROXY_AUTH_EMAIL_HEADER", "")
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_LINK", "")
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_PROVISION", "")
	t.Setenv("HAMMOND_PROXY_AUTH_LOGOUT_URL", "")
	t.Setenv("HAMMOND_OIDC_ENABLED", "true")
	t.Setenv("HAMMOND_OIDC_ISSUER", "https://auth.example.test")
	t.Setenv("HAMMOND_OIDC_CLIENT_ID", "hammond")
	t.Setenv("HAMMOND_OIDC_CLIENT_SECRET", "test-only-secret")

	h := newAPIHarness(t, true)
	const trusted = "192.0.2.10:54321"
	const untrusted = "192.0.2.99:54321"
	const origin = "https://hammond.example.test"
	call := func(peer, method, path string, body any, headers http.Header, cookies []*http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(method, origin+"/api"+path, bytes.NewReader(data))
		req.RemoteAddr = peer
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers { for _, item := range v { req.Header.Add(k, item) } }
		for _, cookie := range cookies { req.AddCookie(cookie) }
		w := httptest.NewRecorder()
		h.router.ServeHTTP(w, req)
		if w.Code != want { t.Fatalf("%s %s: got %d want %d: %s", method,path,w.Code,want,w.Body.String()) }
		return w
	}
	proxyHeaders := func(username, email, context string) http.Header {
		headers := make(http.Header)
		headers.Set("X-Hammond-CSRF", "1")
		headers.Set("Origin", origin)
		if username != "" { headers.Set("Remote-User", username) }
		if email != "" { headers.Set("Remote-Email", email) }
		if context != "" { headers.Set("X-Hammond-Session", context) }
		return headers
	}
	session := "/auth/browser/session"
	adminEmail, driverEmail := testfixture.AdminEmail, testfixture.DriverEmail
	adminHeaders := proxyHeaders("admin", adminEmail, "")
	driverHeaders := proxyHeaders("driver", driverEmail, "")
	none := proxyHeaders("", "", "")
	metadata := func(w *httptest.ResponseRecorder, email, role string) string {
		t.Helper()
		result := decode[map[string]any](t,w.Body.Bytes())
		id, ok := result["sessionId"].(string)
		if !ok || !strings.HasPrefix(id, "proxy_") || result["authMethod"] != "proxy" ||
			result["role"] != role || result["email"] != email || result["token"] != nil || result["refreshToken"] != nil {
			t.Fatal("incorrect proxy session metadata", result)
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.MaxAge >= 0 { t.Fatal("proxy authentication issued a credential cookie") }
		}
		return id
	}

	// Disabled by default. A caller cannot impersonate a user using
	// unsigned headers or a forwarded address.
	call(untrusted,"POST",session,nil,adminHeaders,nil,401)
	t.Setenv("HAMMOND_PROXY_AUTH_ENABLED", "true")
	spoof := adminHeaders.Clone()
	spoof.Set("X-Forwarded-For", "192.0.2.10")
	spoof.Set("Forwarded", "for=192.0.2.10")
	call(untrusted,"POST",session,nil,spoof,nil,403)
	call(untrusted,"GET","/me",nil,spoof,nil,403)
	call(trusted,"POST",session,nil,none,nil,401)
	call(trusted,"POST",session,nil,proxyHeaders("",adminEmail,""),nil,403)
	duplicate := adminHeaders.Clone()
	duplicate.Add("Remote-User","another")
	call(trusted,"POST",session,nil,duplicate,nil,403)
	call(trusted,"POST",session,nil,adminHeaders,nil,403)
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_LINK", "true")

	// A GET cannot automatically enroll an account, nor can a
	// cross-origin POST. OIDC and proxy identities are separate.
	call(trusted,"GET","/me",nil,adminHeaders,nil,403)
	csrf := adminHeaders.Clone()
	csrf.Del("X-Hammond-CSRF")
	call(trusted,"POST",session,nil,csrf,nil,403)
	csrf = adminHeaders.Clone()
	csrf.Set("Origin","https://other.example.test")
	call(trusted,"POST",session,nil,csrf,nil,403)
	if err:=db.DB.Create(&db.OIDCIdentity{Issuer:"https://auth.example.test",Subject:"oidc-admin",UserID:h.fixture.Admin.ID}).Error;err!=nil { t.Fatal(err) }
	var before db.User
	if err:=db.DB.Where("id = ?",h.fixture.Admin.ID).Take(&before).Error;err!=nil { t.Fatal(err) }
	adminHeaders.Set("Remote-Email",strings.ToUpper(adminEmail))
	adminContext := metadata(call(trusted,"POST",session,nil,adminHeaders,nil,200),adminEmail,"ADMIN")
	adminHeaders.Set("X-Hammond-Session",adminContext)
	admin := decode[db.User](t,call(trusted,"GET","/me",nil,adminHeaders,nil,200).Body.Bytes())
	if admin.ID!=before.ID || admin.Role!=before.Role || admin.Name!=before.Name || admin.Currency!=before.Currency ||
		admin.DistanceUnit!=before.DistanceUnit || admin.FuelEconomyFormat!=before.FuelEconomyFormat || len(admin.Vehicles)!=1 {
		t.Fatal("link changed local account or ownership")
	}
	var stored db.User
	if err:=db.DB.Where("id = ?",before.ID).Take(&stored).Error;err!=nil || stored.Password!=before.Password { t.Fatal("local password changed",err) }
	var sessions, grants int64
	if err:=db.DB.Model(&db.AuthSession{}).Count(&sessions).Error;err!=nil || sessions!=0 { t.Fatal("proxy minted local session",sessions,err) }
	if err:=db.DB.Model(&db.AuthAccessToken{}).Count(&grants).Error;err!=nil || grants!=0 { t.Fatal("proxy minted local grant",grants,err) }
	// Session IDs cannot authenticate by themselves and must match the
	// current asserted user, even for reads.
	call(trusted,"GET","/me",nil,proxyHeaders("admin","",""),nil,409)
	call(trusted,"GET","/me",nil,proxyHeaders("","",adminContext),nil,401)
	call(untrusted,"GET","/me",nil,adminHeaders,nil,403)
	call(trusted,"GET","/vehicles/"+h.fixture.KmVehicle.ID,nil,adminHeaders,nil,403)

	driverHeaders.Set("Remote-Groups","admins")
	driverContext:=metadata(call(trusted,"POST",session,nil,driverHeaders,nil,200),driverEmail,"USER")
	driverHeaders.Set("X-Hammond-Session",driverContext)
	if driverContext==adminContext { t.Fatal("identities share cache context") }
	stale:=driverHeaders.Clone()
	stale.Set("X-Hammond-Session",adminContext)
	call(trusted,"GET","/me",nil,stale,nil,409)
	call(trusted,"POST","/settings",map[string]any{"currency":"USD","distanceUnit":0},stale,nil,409)
	call(trusted,"POST","/settings",map[string]any{"currency":"USD","distanceUnit":0},driverHeaders,nil,403)
	call(trusted,"PUT","/vehicles/"+h.fixture.MilesVehicle.ID,map[string]any{},driverHeaders,nil,403)
	call(trusted,"GET","/vehicles/"+h.fixture.MilesVehicle.ID,nil,driverHeaders,nil,200)
	receipts:=decode[[]db.QuickEntry](t,call(trusted,"GET","/me/quickEntries",nil,adminHeaders,nil,200).Body.Bytes())
	if len(receipts)==0 { t.Fatal("missing fixture receipts") }
	call(trusted,"GET","/attachments/"+receipts[0].AttachmentID+"/file",nil,driverHeaders,nil,403)
	csrf=adminHeaders.Clone()
	csrf.Del("X-Hammond-CSRF")
	call(trusted,"POST","/settings",map[string]any{"currency":"USD","distanceUnit":0},csrf,nil,403)
	csrf=adminHeaders.Clone()
	csrf.Set("Sec-Fetch-Site","cross-site")
	call(trusted,"POST","/settings",map[string]any{"currency":"USD","distanceUnit":0},csrf,nil,403)
	call(trusted,"POST","/settings",map[string]any{"currency":"USD","distanceUnit":0},adminHeaders,nil,200)

	// Existing mappings use username, never a subsequent email value.
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_LINK","")
	adminHeaders.Set("Remote-Email",driverEmail)
	if id:=metadata(call(trusted,"POST",session,nil,adminHeaders,nil,200),adminEmail,"ADMIN");id!=adminContext { t.Fatal("email change remapped proxy user") }
	adminHeaders.Del("Remote-Email")
	call(trusted,"GET","/me",nil,adminHeaders,nil,200)
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_LINK","true")
	call(trusted,"POST",session,nil,proxyHeaders("different-admin",adminEmail,""),nil,403)

	// Local password recovery still works on an unasserted route.
	api:=h.login(t,adminEmail,testfixture.Password)
	mixed:=adminHeaders.Clone()
	mixed.Set("Authorization",api.Token)
	call(trusted,"GET","/me",nil,mixed,nil,403)
	call(untrusted,"GET","/me",nil,http.Header{"Authorization":[]string{api.Token}},nil,200)
	credentials:=map[string]string{"email":adminEmail,"password":testfixture.Password}
	login:=call(trusted,"POST","/auth/browser/login",credentials,none,nil,200)
	var access, refresh *http.Cookie
	for _, c:=range login.Result().Cookies() {
		switch c.Name { case "__Host-hammond_access":access=c;case "__Host-hammond_refresh":refresh=c }
	}
	if access==nil || refresh==nil { t.Fatal("local cookie login unavailable") }
	cookies:=[]*http.Cookie{access,refresh}
	call(trusted,"GET","/me",nil,none,cookies,200)
	call(trusted,"GET","/me",nil,proxyHeaders("","",adminContext),cookies,401)
	metadata(call(trusted,"POST",session,nil,driverHeaders,cookies,200),driverEmail,"USER")
	h.request(t,"GET","/me",access.Value,nil,401)
	h.request(t,"POST","/refresh","",map[string]string{"refreshToken":refresh.Value},401)
	call(trusted,"POST","/auth/oidc/start",map[string]string{},driverHeaders,nil,409)
	call(trusted,"GET","/auth/oidc/config",nil,none,nil,200)

	// Proxy logout accurately reports who manages the session; no
	// independent refresh credential survives provider logout.
	t.Setenv("HAMMOND_PROXY_AUTH_LOGOUT_URL","https://auth.example.test/logout")
	out:=decode[map[string]any](t,call(trusted,"POST","/auth/browser/logout",nil,driverHeaders,nil,200).Body.Bytes())
	if out["proxyManaged"]!=true || out["logoutUrl"]!="https://auth.example.test/logout" { t.Fatal(out) }
	call(trusted,"GET","/me",nil,proxyHeaders("","",driverContext),nil,401)
	call(trusted,"POST",session,nil,none,nil,401)
	// A disabled or deleted mapped account cannot be re-enrolled.
	if err:=db.SetDisabledStatusForUser(h.fixture.Driver.ID,true);err!=nil { t.Fatal(err) }
	call(trusted,"GET","/me",nil,driverHeaders,nil,403)
	call(trusted,"POST",session,nil,driverHeaders,nil,403)
	if err:=db.SetDisabledStatusForUser(h.fixture.Driver.ID,false);err!=nil { t.Fatal(err) }
	if err:=db.DB.Model(&db.User{}).Where("id = ?",h.fixture.Driver.ID).Update("deleted_at",time.Now()).Error;err!=nil { t.Fatal(err) }
	call(trusted,"GET","/me",nil,driverHeaders,nil,403)
	call(trusted,"POST",session,nil,driverHeaders,nil,403)

	// Check that the existing local bearer API and OIDC binding were
	// not removed when switching the browser to proxy mode.
	var link db.OIDCIdentity
	if err:=db.DB.Where("issuer = ? AND subject = ?","https://auth.example.test","oidc-admin").Take(&link).Error;err!=nil || link.UserID!=before.ID { t.Fatal("OIDC link changed",err) }
	h.request(t,"GET","/me",api.Token,nil,200)
}

func TestProxyManualLinkAndProvisionPolicies(t *testing.T) {
	t.Setenv("HAMMOND_PROXY_AUTH_ENABLED","true")
	t.Setenv("HAMMOND_PROXY_AUTH_TRUSTED_PROXIES","192.0.2.10")
	t.Setenv("HAMMOND_PROXY_AUTH_NAMESPACE","authelia")
	t.Setenv("HAMMOND_PROXY_AUTH_USER_HEADER","")
	t.Setenv("HAMMOND_PROXY_AUTH_EMAIL_HEADER","")
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_LINK","")
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_PROVISION","")
	t.Setenv("HAMMOND_PROXY_AUTH_LOGOUT_URL","")
	t.Setenv("HAMMOND_PUBLIC_URL","https://hammond.example.test")
	t.Setenv("HAMMOND_INSECURE_HTTP","")
	h:=newAPIHarness(t,true)
	call:=func(path,subject,email string,body any,want int)*httptest.ResponseRecorder {
		t.Helper()
		data,_:=json.Marshal(body)
		req:=httptest.NewRequest("POST","https://hammond.example.test/api"+path,bytes.NewReader(data))
		req.RemoteAddr="192.0.2.10:12345"
		req.Header.Set("Content-Type","application/json")
		req.Header.Set("X-Hammond-CSRF","1")
		req.Header.Set("Origin","https://hammond.example.test")
		req.Header.Set("Remote-User",subject)
		if email!="" { req.Header.Set("Remote-Email",email) }
		w:=httptest.NewRecorder()
		h.router.ServeHTTP(w,req)
		if w.Code!=want { t.Fatalf("%s: got %d want %d: %s",path,w.Code,want,w.Body.String()) }
		return w
	}
	const session="/auth/browser/session"
	const login="/auth/browser/login"
	adminEmail,driverEmail:=testfixture.AdminEmail,testfixture.DriverEmail
	call(session,"external-admin",adminEmail,nil,403)
	creds:=map[string]string{"email":adminEmail,"password":"wrong"}
	call(login,"external-admin",adminEmail,creds,403)
	creds["password"]=testfixture.Password
	call(login,"external-admin",adminEmail,creds,200)
	// Manual proof cannot overwrite an existing association.
	creds["email"]=driverEmail
	call(login,"external-admin",driverEmail,creds,403)
	creds["email"]=adminEmail
	call(login,"other-admin",adminEmail,creds,403)
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_PROVISION","true")
	call(session,"existing-driver",driverEmail,nil,403)
	call(session,"new-without-email","",nil,403)
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_LINK","true")
	duplicate:=db.User{Email:strings.ToUpper(driverEmail),Name:"Duplicate",Role:db.USER}
	if err:=db.DB.Create(&duplicate).Error;err!=nil { t.Fatal(err) }
	call(session,"existing-driver",driverEmail,nil,403)
	if err:=db.DB.Model(&db.User{}).Where("id = ?",duplicate.ID).Update("deleted_at",time.Now()).Error;err!=nil { t.Fatal(err) }
	call(session,"existing-driver",driverEmail,nil,403)
	if err:=db.DB.Unscoped().Delete(&duplicate).Error;err!=nil { t.Fatal(err) }
	if err:=db.SetDisabledStatusForUser(h.fixture.Driver.ID,true);err!=nil { t.Fatal(err) }
	call(session,"existing-driver",driverEmail,nil,403)
	if err:=db.SetDisabledStatusForUser(h.fixture.Driver.ID,false);err!=nil { t.Fatal(err) }
	if err:=db.DB.Model(&db.User{}).Where("id = ?",h.fixture.Driver.ID).Update("deleted_at",time.Now()).Error;err!=nil { t.Fatal(err) }
	call(session,"existing-driver",driverEmail,nil,403)
	if err:=db.DB.Model(&db.User{}).Where("id = ?",h.fixture.Driver.ID).Update("deleted_at",nil).Error;err!=nil { t.Fatal(err) }
	t.Setenv("HAMMOND_PROXY_AUTH_NAMESPACE","different-proxy")
	call(session,"external-admin",adminEmail,nil,403)
	t.Setenv("HAMMOND_PROXY_AUTH_NAMESPACE","authelia")
	// Provisioning is independent of linking and grants ordinary
	// user privileges only, with no installed local password.
	t.Setenv("HAMMOND_PROXY_AUTH_AUTO_LINK","")
	w:=call(session,"new-user","new@example.test",nil,200)
	meta:=decode[map[string]any](t,w.Body.Bytes())
	if meta["role"]!="USER" || meta["email"]!="new@example.test" { t.Fatal(meta) }
	var user db.User
	if err:=db.DB.Where("email = ?","new@example.test").Take(&user).Error;err!=nil || user.Password!="" || user.Role!=db.USER { t.Fatal("unsafe provisioned user",err) }
	var count int64
	if err:=db.DB.Model(&db.UserVehicle{}).Where("user_id = ?",user.ID).Count(&count).Error;err!=nil || count!=0 { t.Fatal("unexpected ownership",err) }
	var total int64
	if err:=db.DB.Model(&db.User{}).Count(&total).Error;err!=nil || total!=3 { t.Fatal("unexpected users",total,err) }
	// The proxy-created account cannot sign in using a known default
	// local password.
	h.request(t,"POST","/login","",map[string]string{"email":"new@example.test","password":testfixture.Password},403)
	var sessions int64
	if err:=db.DB.Model(&db.AuthSession{}).Count(&sessions).Error;err!=nil || sessions!=0 { t.Fatal("proxy enrollment minted sessions",sessions,err) }
}

