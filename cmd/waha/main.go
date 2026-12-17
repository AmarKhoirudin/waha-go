package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/AmarKhoirudin/waha-go/internal/api"
	"github.com/AmarKhoirudin/waha-go/internal/config"
	"github.com/AmarKhoirudin/waha-go/internal/engine"
	"github.com/AmarKhoirudin/waha-go/internal/store"
	"github.com/AmarKhoirudin/waha-go/internal/webhook"
	"github.com/AmarKhoirudin/waha-go/internal/ws"
)

func main() {
	loadDotEnv(".env")

	cfg := config.Load()

	appStore, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("Failed to initialize SQLite store: %v", err)
	}
	defer appStore.Close()

	wsHub := ws.NewHub()
	dispatcher := webhook.NewDispatcher(cfg, appStore)
	manager := engine.NewManager(cfg, appStore, dispatcher, wsHub)

	// Restore saved sessions & start WHATSAPP_START_SESSION
	manager.Boot()

	srv := api.NewServer(cfg, manager)
	httpServer := &http.Server{
		Addr:              cfg.Host + ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 30 * time.Second,
	}

	printBanner(cfg)

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("[waha] received %v, shutting down gracefully...", sig)
	case err := <-errCh:
		log.Fatalf("[waha] HTTP server error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	manager.Shutdown()
	log.Println("[waha] shutdown complete")
}

func printBanner(cfg *config.Config) {
	fmt.Println("============================================================")
	fmt.Printf("  WAHA-Go (WhatsApp HTTP API) v%s | Engine: %s (%s)\n", config.Version, config.EngineName, config.TierName)
	fmt.Println("============================================================")
	fmt.Printf("  Listening   : http://%s:%s\n", cfg.Host, cfg.Port)
	if cfg.SwaggerEnabled {
		fmt.Printf("  Swagger UI  : %s/\n", cfg.BaseURL)
	}
	if cfg.DashboardEnabled {
		fmt.Printf("  Dashboard   : %s/dashboard  (user: %s)\n", cfg.BaseURL, cfg.DashboardUsername)
	}
	fmt.Printf("  WebSocket   : %s/ws?session=*\n", strings.Replace(cfg.BaseURL, "http", "ws", 1))
	if cfg.APIKey != "" {
		fmt.Println("  API Auth    : ENABLED (X-Api-Key required)")
	} else {
		fmt.Println("  API Auth    : DISABLED (set WHATSAPP_API_KEY in production)")
	}
	fmt.Printf("  Data Dir    : %s\n", cfg.DataDir)
	fmt.Println("============================================================")
}

// loadDotEnv loads simple KEY=VALUE pairs from .env without overriding existing environment variables.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}
