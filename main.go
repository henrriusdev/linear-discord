package main

import (
	"errors"
	"log"
	"net"
	"net/http"
	"time"
)

func main() {
	app := &App{
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", app.handleIndex)
	mux.HandleFunc("GET /healthz", app.handleHealth)
	mux.HandleFunc("POST /api/webhook", app.handleLinearWebhook)
	mux.HandleFunc("POST /webhooks/linear", app.handleLinearWebhook)
	mux.HandleFunc("GET /api/webhook", app.handleWebhookInfo)
	mux.HandleFunc("GET /webhooks/linear", app.handleWebhookInfo)

	server := &http.Server{
		Addr:              net.JoinHostPort(envOrDefault("HOST", defaultHost), envOrDefault("PORT", defaultPort)),
		Handler:           withLogging(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("linear-discord-bridge listening on %s", server.Addr)

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
