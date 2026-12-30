package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"homeservercentral/icsproxy/internal/cache"
	"homeservercentral/icsproxy/internal/config"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe local /health endpoint and exit 0 on HTTP 200")
	flag.Parse()

	if *healthcheck {
		port := strings.TrimSpace(os.Getenv("PORT"))
		if port == "" {
			port = config.DefaultPort
		}
		if err := runHealthcheck("http://127.0.0.1:"+port+"/health", 3*time.Second); err != nil {
			fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	fetcher := cache.NewHTTPFetcher(cfg.UpstreamTimeout)
	feedCache := cache.New(cfg.CacheTTL, fetcher, cache.WithFetchTimeout(cfg.UpstreamTimeout))
	metrics := newProxyMetrics(cfg.TrelloICSURL != "", cfg.SchulnetzICSURL != "")
	handler := newProxyServer(cfg, feedCache, metrics, time.Now)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("HTTP server shutdown error: %v", err)
		}
	}()

	log.Printf("ics-proxy listening on :%s (tz=%s, cache_ttl=%s)", cfg.Port, cfg.TZ, cfg.CacheTTL)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("HTTP server error: %v", err)
	}
}

func runHealthcheck(targetURL string, timeout time.Duration) error {
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(targetURL)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}
