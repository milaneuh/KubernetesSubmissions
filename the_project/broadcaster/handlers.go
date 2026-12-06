package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/nats-io/nats.go"
)

type natsMessage struct {
	Text string `json:"text"`
}

type webhookPayload struct {
	User    string `json:"user"`
	Message string `json:"message"`
}

func (app *application) nats(m *nats.Msg) {
	var incoming natsMessage
	text := string(m.Data)
	if err := json.Unmarshal(m.Data, &incoming); err == nil && incoming.Text != "" {
		text = incoming.Text
	}

	app.logger.Info("received nats message", "subject", m.Subject, "message", text)

	if app.webhookURL == "" {
		return
	}

	body, err := json.Marshal(webhookPayload{
		User:    "bot",
		Message: text,
	})
	if err != nil {
		app.logger.Error("failed to marshal webhook payload", "err", err.Error())
		return
	}

	resp, err := app.httpClient.Post(app.webhookURL, "application/json", bytes.NewReader(body))
	if err != nil {
		app.logger.Error("failed to send webhook request", "url", app.webhookURL, "err", err.Error())
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		app.logger.Error("webhook returned non-2xx status", "status", resp.StatusCode, "body", string(respBody))
		return
	}

	app.logger.Info("forwarded message to webhook", "subject", m.Subject, "status", resp.StatusCode)
}

func (app *application) healthz(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK\n"))
}
