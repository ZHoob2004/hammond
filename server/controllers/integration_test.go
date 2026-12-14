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
	db.Migrate()
	f,err:=testfixture.Seed()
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
}
