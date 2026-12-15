package main

import (
	"log"
	"os"
	"net/http"
	"strings"

	"hammond/controllers"
	"hammond/db"
	"hammond/service"

	"github.com/gin-contrib/location"
	"github.com/gin-gonic/contrib/static"
	"github.com/gin-gonic/gin"
	"github.com/jasonlvhit/gocron"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	if _, err := service.LoadProxyAuthConfig(); err != nil {
		log.Fatalf("invalid trusted proxy authentication configuration: %v", err)
	}
	if _, err := db.Init(); err != nil {
		log.Fatalf("initialize database: %v", err)
	}
	if err := db.Migrate(); err != nil {
		log.Fatalf("migrate database: %v", err)
	}
	r := gin.New()
	// The legacy Gin router must not derive redirects or security
	// decisions from client-supplied X-Forwarded-* headers.
	r.RedirectTrailingSlash = false
	r.RedirectFixedPath = false
	r.ForwardedByClientIP = false
	r.Use(controllers.SafeRequestLogger(log.Default()))
	r.Use(setupSettings())
	r.Use(controllers.SafeRecovery(log.Default()))
	r.Use(location.Default())
	r.Use(static.Serve("/", static.LocalFile("./dist", true)))
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Status(http.StatusNotFound)
			return
		}
		c.File("dist/index.html")
	})
	router := r.Group("/api")

	controllers.RegisterAnonController(router)
	controllers.RegisterAnonMasterConroller(router)
	controllers.RegisterSetupController(router)

	router.Use(controllers.AuthMiddleware(true))
	controllers.RegisterUserController(router)
	controllers.RegisterMastersController(router)
	controllers.RegisterAuthController(router)
	controllers.RegisterVehicleController(router)
	controllers.RegisterFilesController(router)
	controllers.RegisteImportController(router)
	controllers.RegisterReportsController(router)

	go assetEnv()
	go intiCron()

	r.Run(":3000") // listen and serve on 0.0.0.0:8080 (for windows "localhost:8080")

}
func setupSettings() gin.HandlerFunc {
	return func(c *gin.Context) {

		c.Writer.Header().Set("X-Clacks-Overhead", "GNU Terry Pratchett")
		c.Header("Referrer-Policy", "no-referrer")

		c.Next()
	}
}

func intiCron() {

	//gocron.Every(uint64(checkFrequency)).Minutes().Do(service.DownloadMissingEpisodes)
	gocron.Every(2).Days().Do(service.CreateBackup)
	<-gocron.Start()
}

func assetEnv() {
	log.Println("Config Dir: ", os.Getenv("CONFIG"))
	log.Println("Assets Dir: ", os.Getenv("DATA"))
}
