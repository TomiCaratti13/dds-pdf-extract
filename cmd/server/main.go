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
func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	port := positive("PORT", 8080)
	handler := server.New(int64(positive("MAX_FILE_SIZE", 12*1024*1024)), positive("MAX_INFLIGHT", 1), pdf.Extract)
	srv := &http.Server{Addr: ":" + strconv.Itoa(port), Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192}
	slog.Info("starting", "port", port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
