// Command matrixadapter is the entrypoint for the two-way Matrix <-> NATS adapter.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"homeservercentral/matrixadapter/internal/backup"
	"homeservercentral/matrixadapter/internal/matrix"
	"homeservercentral/matrixadapter/internal/notify"
)

const (
	notifyStreamName   = "NOTIFICATIONS"
	notifyConsumerName = "matrix-adapter-notify"
	backupStreamName   = "BACKUPS"
	backupConsumerName = "matrix-adapter-backup-tuwunel"
)

type jsPublisher struct {
	js jetstream.JetStream
}

func (p jsPublisher) Publish(ctx context.Context, subject string, payload []byte) error {
	_, err := p.js.Publish(ctx, subject, payload)
	return err
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func newMux(isReady func() bool, m *adapterMetrics) *http.ServeMux {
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
		connected := isReady == nil || isReady()
		m.writePrometheus(w, connected)
	})
	return mux
}

func setupNotifyConsumer(
	ctx context.Context,
	js jetstream.JetStream,
	handler *notify.Handler,
	m *adapterMetrics,
	logger *log.Logger,
) (jetstream.ConsumeContext, error) {
	stream, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:     notifyStreamName,
		Subjects: []string{"notify", "notify.>"},
		Storage:  jetstream.FileStorage,
		MaxAge:   7 * 24 * time.Hour,
	})
	if err != nil {
		return nil, err
	}

	cons, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:       notifyConsumerName,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       30 * time.Second,
		MaxDeliver:    10,
		BackOff:       []time.Duration{5 * time.Second, 15 * time.Second, 60 * time.Second},
		FilterSubject: ">",
	})
	if err != nil {
		return nil, err
	}

	return cons.Consume(func(msg jetstream.Msg) {
		sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()

		eventID, err := handler.Handle(sendCtx, msg.Data())
		if err != nil {
			if errors.Is(err, notify.ErrInvalidPayload) {
				m.notifyInvalid.Add(1)
				logger.Printf("dropping invalid notify message on %s: %v", msg.Subject(), err)
				if termErr := msg.Term(); termErr != nil {
					logger.Printf("failed to term message: %v", termErr)
				}
				return
			}
			m.notifyError.Add(1)
			logger.Printf("failed to deliver notify message on %s (will retry): %v", msg.Subject(), err)
			if nakErr := msg.Nak(); nakErr != nil {
				logger.Printf("failed to nak message: %v", nakErr)
			}
			return
		}

		m.notifySuccess.Add(1)
		logger.Printf("delivered notify message on %s -> matrix event %s", msg.Subject(), eventID)
		if ackErr := msg.Ack(); ackErr != nil {
			logger.Printf("failed to ack message: %v", ackErr)
		}
	})
}

func setupBackupConsumer(
	ctx context.Context,
	js jetstream.JetStream,
	handler *backup.Handler,
	m *adapterMetrics,
	logger *log.Logger,
) (jetstream.ConsumeContext, error) {
	stream, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:              backupStreamName,
		Subjects:          []string{"backup.>", "schedules.backup.>"},
		Storage:           jetstream.FileStorage,
		MaxAge:            7 * 24 * time.Hour,
		AllowMsgSchedules: true,
		AllowRollup:       true,
	})
	if err != nil {
		return nil, err
	}

	cons, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:       backupConsumerName,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       5 * time.Minute,
		MaxDeliver:    3,
		BackOff:       []time.Duration{30 * time.Second, 2 * time.Minute},
		FilterSubject: backup.SubjectRequested,
	})
	if err != nil {
		return nil, err
	}

	return cons.Consume(func(msg jetstream.Msg) {
		reqCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()

		start := time.Now()
		logger.Printf("received backup trigger on %s", msg.Subject())
		if err := handler.HandleRequest(reqCtx); err != nil {
			m.backupError.Add(1)
			m.setBackupLastDuration(time.Since(start))
			logger.Printf("tuwunel backup trigger failed (will retry): %v", err)
			if nakErr := msg.Nak(); nakErr != nil {
				logger.Printf("failed to nak backup message: %v", nakErr)
			}
			return
		}

		m.backupSuccess.Add(1)
		m.setBackupLastDuration(time.Since(start))
		logger.Printf("tuwunel snapshot ready -> published %s", backup.SubjectSnapshotReady)
		if ackErr := msg.Ack(); ackErr != nil {
			logger.Printf("failed to ack backup message: %v", ackErr)
		}
	})
}

func main() {
	logger := log.New(os.Stdout, "matrix-adapter: ", log.LstdFlags|log.Lmsgprefix)

	port := envOr("PORT", "5002")
	natsURL := envOr("NATS_URL", "nats://nats:4222")
	homeserverURL := envOr("HOMESERVER_URL", "http://tuwunel:8008")
	serverName := envOr("MATRIX_SERVER_NAME", "keinstein0.ch")
	botToken := os.Getenv("MATRIX_ADAPTER_BOT_TOKEN")
	defaultTarget := os.Getenv("DEFAULT_NOTIFY_TARGET")
	adminRoom := os.Getenv("TUWUNEL_ADMIN_ROOM")

	matrixClient, err := matrix.NewClient(matrix.Config{
		HomeserverURL: homeserverURL,
		AccessToken:   botToken,
		ServerName:    serverName,
	})
	if err != nil {
		logger.Fatalf("matrix config error: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	nc, err := nats.Connect(
		natsURL,
		nats.Name("matrix-adapter"),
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

	m := &adapterMetrics{}

	notifyHandler := notify.NewHandler(matrixClient, defaultTarget)
	consumeCtx, err := setupNotifyConsumer(ctx, js, notifyHandler, m, logger)
	if err != nil {
		logger.Fatalf("setup notify consumer error: %v", err)
	}
	defer consumeCtx.Stop()

	var backupConsumeCtx jetstream.ConsumeContext
	if adminRoom != "" {
		backupHandler, err := backup.NewHandler(matrixClient, jsPublisher{js: js}, adminRoom)
		if err != nil {
			logger.Fatalf("backup handler config error: %v", err)
		}
		backupConsumeCtx, err = setupBackupConsumer(ctx, js, backupHandler, m, logger)
		if err != nil {
			logger.Fatalf("setup backup consumer error: %v", err)
		}
		defer backupConsumeCtx.Stop()
	} else {
		logger.Println("TUWUNEL_ADMIN_ROOM not set; tuwunel backup trigger consumer disabled")
	}

	logger.Printf(
		"started (port=%s nats=%s homeserver=%s default_target=%q admin_room=%q)",
		port, natsURL, homeserverURL, defaultTarget, adminRoom,
	)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           newMux(nc.IsConnected, m),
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
		if backupConsumeCtx != nil {
			backupConsumeCtx.Stop()
		}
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
