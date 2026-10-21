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
type Server struct {
	slots   chan struct{}
	max     int64
	extract Extractor
}

func New(max int64, concurrency int, extract Extractor) http.Handler {
	s := &Server{slots: make(chan struct{}, concurrency), max: max, extract: extract}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]string{"status": "ok", "service": "extract"})
	})
	mux.HandleFunc("POST /extract", s.handle)
	return mux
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
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		w.Header().Set("Retry-After", "1")
		fail(w, 503, "Servicio ocupado")
		return
	}
	started := time.Now()
	defer func() { slog.Info("extract", "duration_ms", time.Since(started).Milliseconds()) }()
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
	result, err := s.extract(data)
	if err != nil {
		fail(w, 400, "PDF inválido o cifrado")
		return
	}
	reply(w, 200, result)
}
