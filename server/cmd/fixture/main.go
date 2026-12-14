// Generate a synthetic database only in a new/empty destination.
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"hammond/db"
	"hammond/internal/testfixture"
)

func main() {
	config := flag.String("config", "", "directory for a new synthetic hammond.db (required)")
	assets := flag.String("assets", "", "directory for synthetic attachment files (defaults to <config>/assets)")
	flag.Parse()
	if *config == "" { log.Fatal("-config is required") }
	if err := os.MkdirAll(*config, 0700); err != nil { log.Fatal(err) }
	target := filepath.Join(*config, "hammond.db")
	if _, err := os.Stat(target); !os.IsNotExist(err) { log.Fatal("refusing to overwrite ", target) }
	if err := os.Setenv("CONFIG", *config); err != nil { log.Fatal(err) }
	conn, err := db.Init()
	if err != nil { log.Fatal(err) }
	sqlDB, err := conn.DB()
	if err != nil { log.Fatal(err) }
	defer sqlDB.Close()
	if err := db.Migrate(); err != nil { log.Fatal(err) }
	if *assets == "" { *assets = filepath.Join(*config, "assets") }
	if _, err := testfixture.Seed(*assets); err != nil { log.Fatal(err) }
	log.Printf("created synthetic database at %s", target)
}
