package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"tugas4-if4020-17/internal/api"
	"tugas4-if4020-17/internal/config"
	crypt "tugas4-if4020-17/internal/crypto"
	"tugas4-if4020-17/internal/store"
)

func main() {
	cfg := config.Load()
	if _, err := crypt.Parameters(cfg.Profile); err != nil {
		log.Fatal(err)
	}
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           api.NewRouter(db, cfg.Profile),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("server listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
