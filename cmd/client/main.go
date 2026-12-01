package main

import (
	"log"
	"net/http"

	"tugas4-if4020-17/internal/client"
	"tugas4-if4020-17/web"
)

func main() {
	cfg := client.LoadConfig()
	log.Printf("client GUI on http://%s, server %s, keys in %s", cfg.Address, cfg.ServerURL, cfg.KeysDir)
	log.Fatal(http.ListenAndServe(cfg.Address, client.NewService(cfg).Router(web.Files)))
}
