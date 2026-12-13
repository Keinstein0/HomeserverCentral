// Command backupworker runs the NATS-driven restic backup service, or performs
// a manual CLI-only restore when invoked as `backupworker restore ...`.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"homeservercentral/backupworker/internal/restic"
	"homeservercentral/backupworker/internal/worker"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envIntOr(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func parsePaths(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

type jsPublisher struct {
	js jetstream.JetStream
}

func (p jsPublisher) Publish(ctx context.Context, subject string, payload []byte) error {
	_, err := p.js.Publish(ctx, subject, payload)
	return err
}

func newMux(isReady func() bool, h *worker.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		if isReady != nil && !isReady() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("nats disconnected"))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		h.WriteMetrics(w)
	})
	return mux
}

func runRestoreCLI(args []string) int {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	snapshot := fs.String("snapshot", "latest", "restic snapshot ID to restore")
	target := fs.String("target", "", "target directory to restore files into (required)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	runner, err := restic.NewRunner(restic.Config{
		Repo:     os.Getenv("RESTIC_REPOSITORY"),
		Password: os.Getenv("RESTIC_PASSWORD"),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "restore config error: %v\n", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	out, err := runner.Restore(ctx, *snapshot, *target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "restore failed: %v\n", err)
		return 1
	}
	if out != "" {
		fmt.Println(out)
	}
	fmt.Printf("restored snapshot %s into %s\n", *snapshot, *target)
	return 0
}

func setupConsumer(
	ctx context.Context,
	js jetstream.JetStream,
	h *worker.Handler,
	logger *log.Logger,
) (jetstream.ConsumeContext, error) {
	stream, err := js.CreateOrUpdateStream(ctx, worker.BackupsStreamConfig())
	if err != nil {
		return nil, err
	}

	cons, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:       worker.ConsumerBackupTuwunel,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       10 * time.Minute,
		MaxDeliver:    3,
		BackOff:       []time.Duration{30 * time.Second, 2 * time.Minute},
		FilterSubject: worker.SubjectSnapshotReady,
	})
	if err != nil {
		return nil, err
	}

	return cons.Consume(func(msg jetstream.Msg) {
		runCtx, cancel := context.WithTimeout(ctx, 9*time.Minute)
		defer cancel()

		logger.Printf("received %s, starting restic backup...", msg.Subject())
		if err := h.HandleSnapshotReady(runCtx); err != nil {
			logger.Printf("backup failed (will retry): %v", err)
			if nakErr := msg.Nak(); nakErr != nil {
				logger.Printf("failed to nak message: %v", nakErr)
			}
			return
		}

		logger.Println("restic backup + prune completed")
		if ackErr := msg.Ack(); ackErr != nil {
			logger.Printf("failed to ack message: %v", ackErr)
		}
	})
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		os.Exit(runRestoreCLI(os.Args[2:]))
	}

	logger := log.New(os.Stdout, "backup-worker: ", log.LstdFlags|log.Lmsgprefix)

	port := envOr("PORT", "5003")
	natsURL := envOr("NATS_URL", "nats://nats:4222")
	schedule := envOr("BACKUP_SCHEDULE", "0 3 * * *")
	scheduleTZ := envOr("BACKUP_TZ", "Europe/Zurich")
	keepDaily := envIntOr("BACKUP_KEEP_DAILY", 7)
	sourcePaths := parsePaths(envOr("BACKUP_SOURCE_PATHS", "/backup-sources/tuwunel-db,/backup-sources/tuwunel-media"))

	runner, err := restic.NewRunner(restic.Config{
		Repo:      os.Getenv("RESTIC_REPOSITORY"),
		Password:  os.Getenv("RESTIC_PASSWORD"),
		KeepDaily: keepDaily,
		Tag:       "tuwunel",
	})
	if err != nil {
		logger.Fatalf("restic config error: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	nc, err := nats.Connect(
		natsURL,
		nats.Name("backup-worker"),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			logger.Printf("nats disconnected: %v", err)
		}),
		nats.ReconnectHandler(func(c *nats.Conn) {
			logger.Printf("nats reconnected to %s", c.ConnectedUrl())
		}),
	)
	if err != nil {
		logger.Fatalf("nats connect error: %v", err)
	}
	defer nc.Close()

	js, err := jetstream.New(nc)
	if err != nil {
		logger.Fatalf("jetstream init error: %v", err)
	}

	if err := worker.RegisterTuwunelSchedule(ctx, js, schedule, scheduleTZ); err != nil {
		logger.Fatalf("register schedule error: %v", err)
	}
	logger.Printf("registered NATS schedule %q (tz=%s) -> %s", schedule, scheduleTZ, worker.SubjectBackupRequested)

	h := worker.NewHandler(runner, jsPublisher{js: js}, sourcePaths)
	consumeCtx, err := setupConsumer(ctx, js, h, logger)
	if err != nil {
		logger.Fatalf("setup consumer error: %v", err)
	}
	defer consumeCtx.Stop()

	logger.Printf("started (port=%s nats=%s keep_daily=%d paths=%v)", port, natsURL, keepDaily, sourcePaths)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           newMux(nc.IsConnected, h),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		logger.Fatalf("server error: %v", err)
	case <-ctx.Done():
		logger.Println("shutdown signal received, draining...")
		consumeCtx.Stop()
		if err := nc.Drain(); err != nil {
			logger.Printf("nats drain failed: %v", err)
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Printf("graceful shutdown failed: %v", err)
		}
		logger.Println("server stopped")
	}
}
