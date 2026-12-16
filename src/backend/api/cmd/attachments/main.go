// Command attachments migrates existing files to a configured storage location.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
	"github.com/ysnarafat/tenantly/internal/database"
	"github.com/ysnarafat/tenantly/internal/filesafety"
	"github.com/ysnarafat/tenantly/internal/filestorage"
	"github.com/ysnarafat/tenantly/internal/repositories"
	"github.com/ysnarafat/tenantly/internal/services"
)

func main() {
	target := flag.String("target", "", "configured destination location")
	flag.Parse()
	_ = godotenv.Load()
	if *target == "" {
		log.Fatal("-target is required")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	storage, err := filestorage.Load(ctx)
	if err != nil {
		log.Fatal(err)
	}
	db, err := database.Connect(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	scanner, err := filesafety.Load(os.Getenv("ENVIRONMENT") == "production")
	if err != nil {
		log.Fatal(err)
	}
	service := services.NewAttachmentService(repositories.NewSharedAttachmentRepository(db), storage).WithScanner(scanner)
	if err = service.Migrate(ctx, *target); err != nil {
		log.Fatal(err)
	}
	log.Println("Attachment migration verified and complete")
}
