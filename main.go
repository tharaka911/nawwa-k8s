package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
)

type Config struct {
	Port            string
	Version         string
	Env             string
	Greeting        string
	APISecret       string
	StartupDelaySec int
}

func loadConfig() Config {
	delay := 0
	if raw := os.Getenv("STARTUP_DELAY_SEC"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			delay = parsed
		}
	}

	return Config{
		Port:            getEnv("PORT", "8080"),
		Version:         getEnv("APP_VERSION", "v1.0.0"),
		Env:             getEnv("APP_ENV", "local"),
		Greeting:        getEnv("GREETING", "Hello from nawwa-k8s!"),
		APISecret:       os.Getenv("API_SECRET"),
		StartupDelaySec: delay,
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type App struct {
	cfg       Config
	hostname  string
	startedAt time.Time
	healthy   atomic.Bool
	ready     atomic.Bool
	requests  atomic.Int64
	logger    *slog.Logger
}

func NewApp(cfg Config, logger *slog.Logger) *App {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "unknown"
	}

	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}

	app := &App{
		cfg:       cfg,
		hostname:  hostname,
		startedAt: time.Now(),
		logger:    logger,
	}
	app.healthy.Store(true)

	if cfg.StartupDelaySec > 0 {
		app.ready.Store(false)
		go func() {
			time.Sleep(time.Duration(cfg.StartupDelaySec) * time.Second)
			app.ready.Store(true)
			app.logger.Info("startup delay complete, application is now ready", "delay_sec", cfg.StartupDelaySec)
		}()
	} else {
		app.ready.Store(true)
	}

	return app
}

func (a *App) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.handleRoot)
	mux.HandleFunc("GET /healthz", a.handleHealthz)
	mux.HandleFunc("POST /healthz/fail", a.handleHealthzFail)
	mux.HandleFunc("GET /readyz", a.handleReadyz)
	mux.HandleFunc("POST /readyz/toggle", a.handleReadyzToggle)
	mux.HandleFunc("GET /config", a.handleConfig)
	mux.HandleFunc("GET /burn", a.handleBurn)
	mux.HandleFunc("GET /stats", a.handleStats)

	return a.loggingMiddleware(mux)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (a *App) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		a.requests.Add(1)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		a.logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (a *App) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		a.logger.Error("failed to encode json response", "error", err)
	}
}

func (a *App) handleRoot(w http.ResponseWriter, _ *http.Request) {
	a.writeJSON(w, http.StatusOK, map[string]any{
		"service":   "nawwa-k8s",
		"version":   a.cfg.Version,
		"env":       a.cfg.Env,
		"greeting":  a.cfg.Greeting,
		"hostname":  a.hostname,
		"requests":  a.requests.Load(),
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func (a *App) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	if a.healthy.Load() {
		a.writeJSON(w, http.StatusOK, map[string]string{"status": "alive"})
		return
	}
	a.writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy"})
}

func (a *App) handleHealthzFail(w http.ResponseWriter, _ *http.Request) {
	a.healthy.Store(false)
	a.writeJSON(w, http.StatusOK, map[string]string{
		"status":  "unhealthy",
		"message": "liveness probe will now fail",
	})
}

func (a *App) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	if a.ready.Load() {
		a.writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
		return
	}
	a.writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_ready"})
}

func (a *App) handleReadyzToggle(w http.ResponseWriter, _ *http.Request) {
	var next bool
	for {
		cur := a.ready.Load()
		next = !cur
		if a.ready.CompareAndSwap(cur, next) {
			break
		}
	}
	a.writeJSON(w, http.StatusOK, map[string]bool{"ready": next})
}

func (a *App) handleConfig(w http.ResponseWriter, _ *http.Request) {
	a.writeJSON(w, http.StatusOK, map[string]any{
		"version":           a.cfg.Version,
		"env":               a.cfg.Env,
		"greeting":          a.cfg.Greeting,
		"port":              a.cfg.Port,
		"hostname":          a.hostname,
		"secret_configured": a.cfg.APISecret != "",
		"secret_length":     len(a.cfg.APISecret),
	})
}

var burnSink float64

func (a *App) handleBurn(w http.ResponseWriter, r *http.Request) {
	requestedMs := 300
	if raw := r.URL.Query().Get("ms"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			requestedMs = parsed
		}
	}
	if requestedMs < 1 {
		requestedMs = 1
	}
	if requestedMs > 10000 {
		requestedMs = 10000
	}

	target := time.Duration(requestedMs) * time.Millisecond
	start := time.Now()
	var iterations int64
	acc := 0.0001
	for time.Since(start) < target {
		acc += math.Sqrt(float64(iterations) + acc)
		iterations++
	}
	burnSink = acc

	a.writeJSON(w, http.StatusOK, map[string]any{
		"hostname":     a.hostname,
		"requested_ms": requestedMs,
		"elapsed_ms":   time.Since(start).Milliseconds(),
		"iterations":   iterations,
	})
}

func (a *App) handleStats(w http.ResponseWriter, _ *http.Request) {
	a.writeJSON(w, http.StatusOK, map[string]any{
		"hostname":   a.hostname,
		"version":    a.cfg.Version,
		"uptime_sec": int64(time.Since(a.startedAt).Seconds()),
		"requests":   a.requests.Load(),
		"healthy":    a.healthy.Load(),
		"ready":      a.ready.Load(),
	})
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := loadConfig()
	app := NewApp(cfg, logger)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           app.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server starting",
			"addr", srv.Addr,
			"version", cfg.Version,
			"env", cfg.Env,
			"hostname", app.hostname,
			"startup_delay_sec", cfg.StartupDelaySec,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		app.ready.Store(false)
		logger.Info("shutdown signal received, draining connections", "timeout_sec", 10)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}
		logger.Info("server stopped cleanly")
	}
}
