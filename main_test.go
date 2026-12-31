package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestHandler(cfg Config) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewApp(cfg, logger).Routes()
}

func TestRootEndpoint(t *testing.T) {
	handler := newTestHandler(Config{
		Port:     "8080",
		Version:  "v1.2.3",
		Env:      "test",
		Greeting: "Hi Kubernetes!",
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var body struct {
		Service  string `json:"service"`
		Version  string `json:"version"`
		Greeting string `json:"greeting"`
		Hostname string `json:"hostname"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}
	if body.Service != "nawwa-k8s" {
		t.Errorf("expected service nawwa-k8s, got %q", body.Service)
	}
	if body.Version != "v1.2.3" {
		t.Errorf("expected version v1.2.3, got %q", body.Version)
	}
	if body.Greeting != "Hi Kubernetes!" {
		t.Errorf("expected greeting Hi Kubernetes!, got %q", body.Greeting)
	}
	if body.Hostname == "" {
		t.Errorf("expected non-empty hostname")
	}
}

func TestHealthzAndFail(t *testing.T) {
	handler := newTestHandler(Config{Port: "8080", Version: "v1.0.0"})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected initial /healthz 200, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz/fail", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /healthz/fail 200, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected /healthz 503 after fail, got %d", rec.Code)
	}
}

func TestReadyzToggle(t *testing.T) {
	handler := newTestHandler(Config{Port: "8080", Version: "v1.0.0"})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected initial /readyz 200, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/readyz/toggle", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected first /readyz/toggle 200, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected /readyz 503 after first toggle, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/readyz/toggle", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected second /readyz/toggle 200, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /readyz 200 after second toggle, got %d", rec.Code)
	}
}

func TestConfigMasksSecret(t *testing.T) {
	secret := "super-secret-value"
	handler := newTestHandler(Config{
		Port:      "8080",
		Version:   "v1.0.0",
		Env:       "staging",
		Greeting:  "hello",
		APISecret: secret,
	})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /config 200, got %d", rec.Code)
	}

	raw := rec.Body.String()
	if strings.Contains(raw, secret) {
		t.Fatalf("response body must not expose raw secret")
	}

	var body struct {
		SecretConfigured bool `json:"secret_configured"`
		SecretLength     int  `json:"secret_length"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}
	if !body.SecretConfigured {
		t.Errorf("expected secret_configured true")
	}
	if body.SecretLength != len(secret) {
		t.Errorf("expected secret_length %d, got %d", len(secret), body.SecretLength)
	}
}

func TestBurnEndpoint(t *testing.T) {
	handler := newTestHandler(Config{Port: "8080", Version: "v1.0.0"})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/burn?ms=25", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /burn 200, got %d", rec.Code)
	}

	var body struct {
		ElapsedMs  int64 `json:"elapsed_ms"`
		Iterations int64 `json:"iterations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode JSON: %v", err)
	}
	if body.ElapsedMs < 20 {
		t.Errorf("expected elapsed_ms >= 20, got %d", body.ElapsedMs)
	}
	if body.Iterations <= 0 {
		t.Errorf("expected iterations > 0, got %d", body.Iterations)
	}
}
