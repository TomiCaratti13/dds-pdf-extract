package main

import (
	"github.com/TomiCaratti13/dds-pdf-extract/internal/pdf"
	"github.com/TomiCaratti13/dds-pdf-extract/internal/server"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"
)

func positive(name string, fallback int) int {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		slog.Error("Configuración inválida", "variable", name)
		os.Exit(1)
	}
	return n
}

func nonNegative(name string, fallback int) int {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		slog.Error("Configuración inválida", "variable", name)
		os.Exit(1)
	}
	return n
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	port := positive("PORT", 8080)
	opts := server.Options{
		MaxFileSize:   int64(positive("MAX_FILE_SIZE", 12*1024*1024)),
		Concurrency:   positive("MAX_INFLIGHT", 1),
		CacheCapacity: nonNegative("CACHE_SIZE", 64),
		CacheTTL:      time.Duration(positive("CACHE_TTL_SECONDS", 300)) * time.Second,
		RateLimitRPS:  float64(nonNegative("RATE_LIMIT_RPS", 500)),
		RateBurst:     nonNegative("RATE_LIMIT_BURST", 500),
	}
	handler := server.NewWithOptions(opts, pdf.Extract)
	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    8192,
	}
	slog.Info("starting", "port", port, "max_inflight", opts.Concurrency, "cache_size", opts.CacheCapacity)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
