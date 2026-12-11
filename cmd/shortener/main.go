package main

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"time"

	"shortener/internal/app"
)

func main() {
	const baseURL = "http://localhost:8080"

	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		log.Fatalf("generate cookie signing key: %v", err)
	}

	server := &http.Server{
		Addr:              "localhost:8080",
		Handler:           app.New(baseURL, key),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Listening on %s", baseURL)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve HTTP: %v", err)
	}
}
