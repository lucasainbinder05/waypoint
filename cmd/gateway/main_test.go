package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func call(h http.Handler, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body)))
	return w
}
func prompt(model string) string {
	return fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"hi"}]}`, model)
}
func TestRejectBeforeRouting(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected upstream request") }))
	defer upstream.Close()
	h := gateway(upstream.URL, time.Second)
	for _, c := range []struct {
		body   string
		status int
	}{
		{prompt("unknown"), 404}, {prompt("mock-a") + "{}", 422},
		{`{"model":"mock-a","messages":[]}`, 422},
		{strings.Replace(prompt("mock-a"), "{", `{"stream":true,`, 1), 422},
		{strings.Replace(prompt("mock-a"), "{", `{"url":"example",`, 1), 422},
	} {
		if w := call(h, c.body); w.Code != c.status {
			t.Fatalf("%s returned %d", c.body, w.Code)
		}
	}
}
func TestProviderErrors(t *testing.T) {
	for _, c := range []struct {
		name       string
		status     int
		raw, delay string
		expected   int
		retry      string
	}{
		{"invalid", 200, "{}", "", 502, ""},
		{"oversize", 200, strings.Repeat("a", 70000), "", 502, ""},
		{"unavailable", 503, "private", "", 502, ""},
		{"limited", 429, "", "5", 429, "5"},
		{"invalid delay", 429, "", "-1", 429, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", c.delay)
				w.WriteHeader(c.status)
				fmt.Fprint(w, c.raw)
			}))
			defer s.Close()
			w := call(gateway(s.URL, time.Second), prompt("mock-a"))
			var body map[string]string
			if w.Code != c.expected || w.Header().Get("Retry-After") != c.retry || json.Unmarshal(w.Body.Bytes(), &body) != nil || body["request_id"] == "" || body["request_id"] != w.Header().Get("X-Request-ID") {
				t.Fatal(w)
			}
		})
	}
}
func TestParallelRouting(t *testing.T) {
	ready := make(chan bool, 2)
	release := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct{ Turns []map[string]string }
		if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Turns) != 1 || payload.Turns[0]["speaker"] != "user" || payload.Turns[0]["text"] != "hi" {
			t.Error("bad translation")
		}
		ready <- true
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		fmt.Fprintf(w, `{"reply":%q,"tokens":7}`, r.URL.Path)
	}))
	defer s.Close()
	h := gateway(s.URL, 3*time.Second)
	answers := make(chan *httptest.ResponseRecorder, 2)
	for _, m := range []string{"mock-a", "mock-b"} {
		go func() { answers <- call(h, prompt(m)) }()
	}
	for range 2 {
		select {
		case <-ready:
		case <-time.After(2 * time.Second):
			close(release)
			t.Fatal("requests serialized")
		}
	}
	close(release)
	seen := map[string]bool{}
	for range 2 {
		w := <-answers
		var c Completion
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &c) != nil || c.ID == "" || seen[c.ID] || c.Provider != map[string]string{"mock-a": "alpha", "mock-b": "beta"}[c.Model] || c.Message.Content != "/"+c.Provider || c.TotalTokens == nil || *c.TotalTokens != 7 {
			t.Fatal(w)
		}
		seen[c.ID] = true
	}
}
func TestDeadline(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v any
		json.NewDecoder(r.Body).Decode(&v)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			t.Error("deadline not propagated")
		}
	}))
	defer s.Close()
	w := call(gateway(s.URL, 100*time.Millisecond), prompt("mock-b"))
	if w.Code != 504 {
		t.Fatal(w)
	}
}
func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(prompt("mock-a"))).WithContext(ctx)
	w := httptest.NewRecorder()
	gateway("http://127.0.0.1:1", time.Second).ServeHTTP(w, r)
	if w.Body.Len() != 0 {
		t.Fatal("wrote to canceled client")
	}
}
