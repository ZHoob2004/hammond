package controllers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"hammond/controllers"
	"hammond/db"
	"hammond/internal/testfixture"
	"hammond/models"

	"github.com/gin-gonic/gin"
)

func TestSyntheticDatabaseAPI(t *testing.T) {
	t.Setenv("CONFIG",t.TempDir())
	t.Setenv("JWT_SECRET","fixture-only-jwt-signing-key")
	conn,err:=db.Init()
	if err!=nil {t.Fatal(err)}
	sqlDB,err:=conn.DB()
	if err!=nil {t.Fatal(err)}
	t.Cleanup(func(){sqlDB.Close()})
	if err := db.Migrate(); err != nil { t.Fatal(err) }
	f,err:=testfixture.Seed(t.TempDir())
	if err!=nil {t.Fatal(err)}
	gin.SetMode(gin.TestMode)
	r:=gin.New()
	router:=r.Group("/api")
	controllers.RegisterAnonController(router)
	controllers.RegisterAnonMasterConroller(router)
	controllers.RegisterSetupController(router)
	router.Use(controllers.AuthMiddleware(true))
	controllers.RegisterAuthController(router)
	controllers.RegisterVehicleController(router)
	controllers.RegisterReportsController(router)
	controllers.RegisterFilesController(router)

	request:=func(method,path string,body any,token string,want int) []byte {
		t.Helper()
		data,err:=json.Marshal(body)
		if err!=nil {t.Fatal(err)}
		req:=httptest.NewRequest(method,"/api"+path,bytes.NewReader(data))
		req.Header.Set("Content-Type","application/json")
		if token!="" {req.Header.Set("Authorization",token)}
		w:=httptest.NewRecorder()
		r.ServeHTTP(w,req)
		if w.Code!=want {t.Fatalf("%s %s: got %d want %d: %s",method,path,w.Code,want,w.Body.String())}
		return w.Body.Bytes()
	}
	request(http.MethodGet,"/me",nil,"",http.StatusUnauthorized)
	request(http.MethodGet,"/masters",nil,"",http.StatusOK)
	request(http.MethodPost,"/login",map[string]string{"email":testfixture.AdminEmail,"password":"wrong-password"},"",http.StatusForbidden)
	var auth models.LoginResponse
	if err:=json.Unmarshal(request(http.MethodPost,"/login",map[string]string{"email":testfixture.AdminEmail,"password":testfixture.Password},"",http.StatusOK),&auth);err!=nil {t.Fatal(err)}
	if auth.Token=="" || auth.RefreshToken=="" || auth.Email!=testfixture.AdminEmail {t.Fatalf("invalid login response: %+v",auth)}
	var me db.User
	if err:=json.Unmarshal(request(http.MethodGet,"/me",nil,auth.Token,http.StatusOK),&me);err!=nil {t.Fatal(err)}
	if me.ID!=f.Admin.ID {t.Fatalf("wrong user: %s",me.ID)}
	request(http.MethodPost,"/refresh",map[string]string{"refreshToken":auth.RefreshToken},auth.Token,http.StatusOK)
	vehiclePath:="/vehicles/"+f.MilesVehicle.ID
	var fillups []db.Fillup
	if err:=json.Unmarshal(request(http.MethodGet,vehiclePath+"/fillups",nil,auth.Token,http.StatusOK),&fillups);err!=nil {t.Fatal(err)}
	if len(fillups)!=4 {t.Fatalf("got %d fixture fillups, want 4",len(fillups))}
	request(http.MethodGet,vehiclePath+"/stats",nil,auth.Token,http.StatusOK)
	request(http.MethodGet,vehiclePath+"/mileage?since=2024-01-01T00%3A00%3A00Z&mileageOption=mpg",nil,auth.Token,http.StatusOK)
	var expenses []db.Expense
	if err:=json.Unmarshal(request(http.MethodGet,vehiclePath+"/expenses",nil,auth.Token,http.StatusOK),&expenses);err!=nil {t.Fatal(err)}
	if len(expenses)!=1 || expenses[0].Amount!=45 {t.Fatalf("unexpected expenses: %+v",expenses)}
	var users []models.UserVehicleSimpleModel
	if err := json.Unmarshal(request(http.MethodGet, vehiclePath+"/users", nil, auth.Token, http.StatusOK), &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 {
		t.Fatalf("unexpected vehicle sharing: %+v", users)
	}
	var owners int
	for _, user := range users {
		if user.IsOwner {
			owners++
			if user.UserID != f.Admin.ID {
				t.Fatalf("unexpected owner: %s", user.UserID)
			}
		}
	}
	if owners != 1 {
		t.Fatalf("expected one owner, got %d", owners)
	}

	var quickEntries []db.QuickEntry
	if err := json.Unmarshal(request(http.MethodGet, "/me/quickEntries", nil, auth.Token, http.StatusOK), &quickEntries); err != nil {
		t.Fatal(err)
	}
	if len(quickEntries) != 2 {
		t.Fatalf("expected two quick entries, got %d", len(quickEntries))
	}
	processed := 0
	for _, entry := range quickEntries {
		if entry.ProcessDate != nil {
			processed++
		}
		data := request(http.MethodGet, "/attachments/"+entry.AttachmentID+"/file", nil, auth.Token, http.StatusOK)
		if !bytes.HasPrefix(data, []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
			t.Fatal("fixture receipt was not a PNG")
		}
	}
	if processed != 1 {
		t.Fatalf("expected one processed entry, got %d", processed)
	}
	var attachments []db.Attachment
	if err := json.Unmarshal(request(http.MethodGet, vehiclePath+"/attachments", nil, auth.Token, http.StatusOK), &attachments); err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 {
		t.Fatalf("expected one vehicle attachment, got %d", len(attachments))
	}
	if got := request(http.MethodGet, "/attachments/"+attachments[0].ID+"/file", nil, auth.Token, http.StatusOK); string(got) != "Synthetic maintenance record\n" {
		t.Fatalf("unexpected attachment contents: %q", got)
	}

	var driverAuth models.LoginResponse
	if err := json.Unmarshal(request(http.MethodPost, "/login", map[string]string{"email":testfixture.DriverEmail,"password":testfixture.Password}, "", http.StatusOK), &driverAuth); err != nil {
		t.Fatal(err)
	}
	var driverVehicles []db.Vehicle
	if err := json.Unmarshal(request(http.MethodGet, "/me/vehicles", nil, driverAuth.Token, http.StatusOK), &driverVehicles); err != nil {
		t.Fatal(err)
	}
	if len(driverVehicles) != 2 {
		t.Fatalf("expected two accessible vehicles, got %d", len(driverVehicles))
	}
	if err := db.SetDisabledStatusForUser(f.Driver.ID, true); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, "/login", map[string]string{"email":testfixture.DriverEmail,"password":testfixture.Password}, "", http.StatusForbidden)
}
