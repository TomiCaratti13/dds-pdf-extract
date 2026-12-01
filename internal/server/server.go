package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/TomiCaratti13/dds-pdf-extract/internal/pdf"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"
)

type Extractor func([]byte) (pdf.Result, error)

type Options struct {
	MaxFileSize   int64
	Concurrency   int
	CacheCapacity int
	CacheTTL      time.Duration
	RateLimitRPS  float64
	RateBurst     int
}

type Server struct {
	slots   chan struct{}
	max     int64
	extract Extractor
	cache   *ResultCache
	limiter *TokenBucket
}

func New(max int64, concurrency int, extract Extractor) http.Handler {
	return NewWithOptions(Options{
		MaxFileSize:   max,
		Concurrency:   concurrency,
		CacheCapacity: 64,
		CacheTTL:      5 * time.Minute,
		RateLimitRPS:  0,
		RateBurst:     0,
	}, extract)
}

func NewWithOptions(opts Options, extract Extractor) http.Handler {
	if opts.Concurrency < 1 {
		opts.Concurrency = 1
	}
	s := &Server{
		slots:   make(chan struct{}, opts.Concurrency),
		max:     opts.MaxFileSize,
		extract: extract,
		cache:   NewResultCache(opts.CacheCapacity, opts.CacheTTL),
		limiter: NewTokenBucket(opts.RateLimitRPS, opts.RateBurst),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w, r)
		reply(w, 200, map[string]string{"status": "ok", "service": "extract"})
	})
	mux.HandleFunc("POST /extract", s.handle)
	return mux
}

func setSecurityHeaders(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if r != nil {
		if corrID := r.Header.Get("X-Correlation-ID"); corrID != "" {
			w.Header().Set("X-Correlation-ID", corrID)
		}
	}
}

func reply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"detail": message})
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w, r)
	corrID := r.Header.Get("X-Correlation-ID")
	if !s.limiter.Allow() {
		w.Header().Set("Retry-After", "1")
		fail(w, http.StatusTooManyRequests, "Límite de peticiones excedido (Rate Limit)")
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.Header().Set("Retry-After", "1")
		fail(w, 503, "Servicio ocupado")
		return
	}
	started := time.Now()
	defer func() {
		slog.Info("extract", "duration_ms", time.Since(started).Milliseconds(), "correlation_id", corrID)
	}()
	r.Body = http.MaxBytesReader(w, r.Body, s.max+64*1024)
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		fail(w, 415, "Content-Type inválido")
		return
	}
	var data []byte
	if media == "multipart/form-data" {
		reader, e := r.MultipartReader()
		if e != nil {
			fail(w, 400, "Multipart inválido")
			return
		}
		part, e := reader.NextPart()
		if e != nil || part.FormName() != "file" || part.FileName() == "" {
			fail(w, 400, "Se requiere file")
			return
		}
		data, err = io.ReadAll(io.LimitReader(part, s.max+1))
		if err == nil && int64(len(data)) <= s.max {
			_, e = reader.NextPart()
			if e != io.EOF {
				fail(w, 400, "Se admite un único archivo completo")
				return
			}
		}
	} else if media == "application/pdf" || media == "application/octet-stream" {
		data, err = io.ReadAll(io.LimitReader(r.Body, s.max+1))
	} else {
		fail(w, 415, "Se requiere PDF o multipart")
		return
	}
	var tooLarge *http.MaxBytesError
	if int64(len(data)) > s.max || errors.As(err, &tooLarge) {
		fail(w, 413, "PDF demasiado grande")
		return
	}
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		fail(w, 400, "PDF inválido")
		return
	}
	if cached, ok := s.cache.Get(data); ok {
		w.Header().Set("X-Cache", "HIT")
		reply(w, 200, cached)
		return
	}
	result, err := s.extract(data)
	if err != nil {
		fail(w, 400, "PDF inválido o cifrado")
		return
	}
	s.cache.Put(data, result)
	w.Header().Set("X-Cache", "MISS")
	reply(w, 200, result)
}
