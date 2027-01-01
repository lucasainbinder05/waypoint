// Waypoint's local gateway accepts non-streaming chat requests for two mock models.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Chat struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

func (c Chat) valid() bool {
	if strings.TrimSpace(c.Model) == "" || len(c.Messages) == 0 || len(c.Messages) > 32 || c.Stream {
		return false
	}
	for _, m := range c.Messages {
		switch m.Role {
		case "user", "system", "assistant":
		default:
			return false
		}
		if strings.TrimSpace(m.Content) == "" || len(m.Content) > 4096 {
			return false
		}
	}
	return true
}

type Completion struct {
	ID          string  `json:"id"`
	Model       string  `json:"model"`
	Provider    string  `json:"provider"`
	Message     Message `json:"message"`
	TotalTokens *int    `json:"total_tokens"`
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func gateway(base string, timeout time.Duration) http.Handler {
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	providers := map[string]adapter{
		"mock-a": {client, base + "/alpha", "alpha"},
		"mock-b": {client, base + "/beta", "beta"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { write(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var id [16]byte
		rand.Read(id[:])
		rid := hex.EncodeToString(id[:])
		w.Header().Set("X-Request-ID", rid)
		provider, status := "-", 200
		defer func() { log.Printf("id=%s provider=%s status=%d elapsed=%v", rid, provider, status, time.Since(start)) }()
		fail := func(code int, reason string) {
			status = code
			write(w, status, map[string]string{"error": reason, "request_id": rid})
		}
		var chat Chat
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
		dec.DisallowUnknownFields()
		if dec.Decode(&chat) != nil || dec.Decode(new(any)) != io.EOF || !chat.valid() {
			fail(422, "invalid_request")
			return
		}
		a, ok := providers[chat.Model]
		if !ok {
			fail(404, "unknown_model")
			return
		}
		provider = a.name
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		output, err := a.complete(ctx, chat.Messages)
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			status = 499 // client disconnected, no response to send
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			fail(504, "provider_timeout")
		case errors.Is(err, errLimited):
			if output.retry != "" {
				w.Header().Set("Retry-After", output.retry)
			}
			fail(429, "rate_limited")
		case err != nil:
			fail(502, "provider_error")
		default:
			write(w, 200, Completion{"chat-" + rid, chat.Model, provider, Message{"assistant", output.Reply}, output.Tokens})
		}
	})
	return mux
}

func main() {
	base := strings.TrimRight(os.Getenv("MOCK_URL"), "/")
	if base == "" {
		base = "http://127.0.0.1:9000"
	}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8100"
	}
	deadline := 2 * time.Second
	if s := os.Getenv("PROVIDER_TIMEOUT"); s != "" {
		var err error
		deadline, err = time.ParseDuration(s)
		if err != nil || deadline <= 0 {
			log.Fatal("PROVIDER_TIMEOUT must be a positive duration")
		}
	}
	srv := http.Server{Addr: addr, Handler: gateway(base, deadline), ReadTimeout: 10 * time.Second, WriteTimeout: deadline + 15*time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Waypoint listening on %s", addr)
	log.Fatal(srv.ListenAndServe())
}
