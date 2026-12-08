package main

import (
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/nats-io/nats.go"
)

type application struct {
	logger     *slog.Logger
	webhookURL string
	httpClient *http.Client
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		log.Fatal("missing required environment variable PORT")
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	webhookURL := os.Getenv("WEBHOOK_URL")
	if webhookURL == "" {
		slog.Warn("WEBHOOK_URL is not set; messages will be logged only")
	}

	app := &application{
		logger:     logger,
		webhookURL: webhookURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /broadcaster/healthz", app.healthz)

	nc, err := nats.Connect(os.Getenv("NATS_URL"))
	if err != nil {
		slog.Error("could not connect to nats", "err", err.Error())
		panic(err.Error())
	}
	defer nc.Drain()

	subject := os.Getenv("NATS_SUBJECT_PREFIX") + "todo.*"
	if _, err := nc.QueueSubscribe(subject, "broadcasters", app.nats); err != nil {
		slog.Error("could not subscribe to nats", "subject", subject, "err", err.Error())
		panic(err.Error())
	}

	slog.Info("server started", "port", port, "subject", subject)
	err = http.ListenAndServe(":"+port, mux)
	if err != nil {
		slog.Error("could not start the server", "err", err.Error())
		log.Fatal("Could not start the server\n", err)
	}
}
