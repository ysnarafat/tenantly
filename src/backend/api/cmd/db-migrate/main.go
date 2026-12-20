// db-migrate runs only schema changes, without requiring application secrets.
package main

import (
	"log"
	"os"

	"github.com/ysnarafat/tenantly/internal/database"
)

func main() {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is required")
	}
	// Validate inputs before making any database changes.
	if len(os.Args) != 2 {
		log.Fatal("Usage: db-migrate <grants.sql>")
	}
	grants, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	if err := database.RunMigrations(url); err != nil {
		log.Fatal(err)
	}
	// Reapply runtime grants after every schema upgrade.
	db, err := database.Connect(url)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(string(grants)); err != nil {
		log.Fatal(err)
	}
	log.Print("Migrations and runtime grants applied")
}
