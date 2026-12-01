package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/TomiCaratti13/dds-pdf-extract/internal/pdf"
	"mime/multipart"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestContractAndValidation(t *testing.T) {
	handler := New(10, 1, func(data []byte) (pdf.Result, error) {
		return pdf.Result{Content: "## Página 1", PageCount: 1, Text: "Texto"}, nil
	})
	for _, tc := range []struct {
		body string
		code int
	}{{"%PDF-ok", 200}, {"%PDF-12345", 200}, {"bad", 400}, {"%PDF-123456", 413}} {
		req := httptest.NewRequest("POST", "/extract", bytes.NewBufferString(tc.body))
		req.Header.Set("Content-Type", "application/pdf")
		req.Header.Set("X-Correlation-ID", "corr-123")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("want %d got %d: %s", tc.code, w.Code, w.Body)
		}
		if w.Code == 200 {
			var result pdf.Result
			_ = json.Unmarshal(w.Body.Bytes(), &result)
			if result.PageCount != 1 || result.Content == "" {
				t.Fatal("invalid contract")
			}
			if w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("missing security headers")
			}
			if w.Header().Get("X-Correlation-ID") != "corr-123" {
				t.Fatal("missing correlation ID echo")
			}
		}
	}
}

func TestMultipartSingleAndMultipleFiles(t *testing.T) {
	handler := New(200, 1, func(data []byte) (pdf.Result, error) {
		if bytes.Contains(data, []byte("encrypted")) {
			return pdf.Result{}, errors.New("encrypted pdf")
		}
		return pdf.Result{Content: "## Página 1\n\nTexto", PageCount: 1, Text: "Texto"}, nil
	})

	// 1. Multipart válido con un único archivo
	var buf1 bytes.Buffer
	mw1 := multipart.NewWriter(&buf1)
	fw1, _ := mw1.CreateFormFile("file", "doc.pdf")
	_, _ = fw1.Write([]byte("%PDF-1.4 valid"))
	_ = mw1.Close()
	req1 := httptest.NewRequest("POST", "/extract", &buf1)
	req1.Header.Set("Content-Type", mw1.FormDataContentType())
	w1 := httptest.NewRecorder()
	handler.ServeHTTP(w1, req1)
	if w1.Code != 200 {
		t.Fatalf("expected 200 on single multipart file, got %d", w1.Code)
	}

	// 2. Multipart con múltiples archivos rechazado con 400
	var buf2 bytes.Buffer
	mw2 := multipart.NewWriter(&buf2)
	f1, _ := mw2.CreateFormFile("file", "a.pdf")
	_, _ = f1.Write([]byte("%PDF-1.4 a"))
	f2, _ := mw2.CreateFormFile("file", "b.pdf")
	_, _ = f2.Write([]byte("%PDF-1.4 b"))
	_ = mw2.Close()
	req2 := httptest.NewRequest("POST", "/extract", &buf2)
	req2.Header.Set("Content-Type", mw2.FormDataContentType())
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	if w2.Code != 400 {
		t.Fatalf("expected 400 on multiple multipart files, got %d", w2.Code)
	}

	// 3. PDF cifrado/corrupto devuelve 400
	req3 := httptest.NewRequest("POST", "/extract", bytes.NewBufferString("%PDF-encrypted"))
	req3.Header.Set("Content-Type", "application/pdf")
	w3 := httptest.NewRecorder()
	handler.ServeHTTP(w3, req3)
	if w3.Code != 400 {
		t.Fatalf("expected 400 on encrypted PDF, got %d", w3.Code)
	}

	// 4. Content-Type inválido devuelve 415
	req4 := httptest.NewRequest("POST", "/extract", bytes.NewBufferString("%PDF-1.4"))
	req4.Header.Set("Content-Type", "text/plain")
	w4 := httptest.NewRecorder()
	handler.ServeHTTP(w4, req4)
	if w4.Code != 415 {
		t.Fatalf("expected 415 on unsupported content-type, got %d", w4.Code)
	}
}

func TestAdmissionRejectsWithoutReading(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	handler := New(100, 1, func(data []byte) (pdf.Result, error) { close(entered); <-release; return pdf.Result{}, nil })
	done := make(chan struct{})
	go func() {
		defer close(done)
		req := httptest.NewRequest("POST", "/extract", bytes.NewBufferString("%PDF-test"))
		req.Header.Set("Content-Type", "application/pdf")
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}()
	<-entered
	req := httptest.NewRequest("POST", "/extract", bytes.NewBufferString("%PDF-test"))
	req.Header.Set("Content-Type", "application/pdf")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	close(release)
	<-done
	if w.Code != 503 || w.Header().Get("Retry-After") == "" {
		t.Fatal("missing backpressure")
	}
}

func TestCacheHitAvoidsReExtraction(t *testing.T) {
	var calls atomic.Int32
	handler := NewWithOptions(Options{
		MaxFileSize:   100,
		Concurrency:   2,
		CacheCapacity: 16,
		CacheTTL:      time.Minute,
	}, func(data []byte) (pdf.Result, error) {
		calls.Add(1)
		return pdf.Result{Content: "## Página 1\n\nCached", PageCount: 1, Text: "Cached"}, nil
	})

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest("POST", "/extract", bytes.NewBufferString("%PDF-cache-test"))
		req.Header.Set("Content-Type", "application/pdf")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("unexpected status: %d", w.Code)
		}
		if i == 0 && w.Header().Get("X-Cache") != "MISS" {
			t.Fatalf("expected first call X-Cache=MISS, got %s", w.Header().Get("X-Cache"))
		}
		if i > 0 && w.Header().Get("X-Cache") != "HIT" {
			t.Fatalf("expected subsequent call X-Cache=HIT, got %s", w.Header().Get("X-Cache"))
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected extractor to run once due to cache, ran %d times", calls.Load())
	}
}

func TestRateLimiterRejectsWith429(t *testing.T) {
	handler := NewWithOptions(Options{
		MaxFileSize:  100,
		Concurrency:  2,
		RateLimitRPS: 1,
		RateBurst:    1,
	}, func(data []byte) (pdf.Result, error) {
		return pdf.Result{Content: "## Página 1", PageCount: 1, Text: "OK"}, nil
	})

	req1 := httptest.NewRequest("POST", "/extract", bytes.NewBufferString("%PDF-1"))
	req1.Header.Set("Content-Type", "application/pdf")
	w1 := httptest.NewRecorder()
	handler.ServeHTTP(w1, req1)
	if w1.Code != 200 {
		t.Fatalf("expected 200 on first request, got %d", w1.Code)
	}

	req2 := httptest.NewRequest("POST", "/extract", bytes.NewBufferString("%PDF-2"))
	req2.Header.Set("Content-Type", "application/pdf")
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)
	if w2.Code != 429 || w2.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 Too Many Requests on burst overflow, got %d", w2.Code)
	}
}
