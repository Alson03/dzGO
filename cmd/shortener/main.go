// Команда shortener запускает HTTP-сервис сокращения ссылок.
package main

import (
	"log"
	"net/http"
	"time"

	"shortener/internal/app"
	"shortener/internal/storage"
)

const (
	serverAddr = "localhost:8080"
	baseURL    = "http://localhost:8080"
)

func main() {
	service := app.New(storage.NewMemory(), baseURL)

	server := &http.Server{
		Addr:              serverAddr,
		Handler:           service.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("сервис запущен: %s", baseURL)
	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("сервер остановлен: %v", err)
	}
}
