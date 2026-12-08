package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/johnson434/forti-lover-community/internal/app"
)

func main() {
	if os.Getenv("APP_ENV") == "" || os.Getenv("APP_ENV") == "dev" {
		if err := loadLocalEnv(".env"); err != nil {
			log.Fatal(err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	seed := flag.Bool("seed-posts", false, "insert bundled example posts and exit")
	demo := flag.Bool("seed-pagination-demo", false, "insert pagination test posts into local DynamoDB")
	flag.Parse()

	environment := os.Getenv("APP_ENV")
	if environment == "" {
		environment = "dev"
	}
	store, err := openPosts(ctx, environment, *seed || *demo, *demo)
	if err != nil {
		log.Fatal(err)
	}
	if *seed || *demo {
		log.Print("Sample posts initialized")
		return
	}
	if baseURL := os.Getenv("PUBLIC_BASE_URL"); environment == "prod" && baseURL != "" && !strings.HasPrefix(baseURL, "https://") {
		log.Fatal("PUBLIC_BASE_URL must use HTTPS in prod")
	}
	handler, err := app.NewCommunityHandler(store, app.AuthConfig{
		ClientID: os.Getenv("GOOGLE_CLIENT_ID"), ClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		BaseURL: os.Getenv("PUBLIC_BASE_URL"), SessionKey: os.Getenv("SESSION_KEY"),
		AdminSubjects: os.Getenv("ADMIN_GOOGLE_SUBJECTS"),
	})
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("Starting HTTP server on %s (env=%s)", server.Addr, environment)

	stopped := make(chan error, 1)
	go func() {
		stopped <- server.ListenAndServe()
	}()

	select {
	case err := <-stopped:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			log.Fatal(err)
		}
	}
}
