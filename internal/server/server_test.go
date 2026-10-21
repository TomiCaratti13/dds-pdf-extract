package server

import (
	"bytes"
	"encoding/json"
	"github.com/TomiCaratti13/dds-pdf-extract/internal/pdf"
	"net/http/httptest"
	"testing"
)

func TestContractAndValidation(t *testing.T) {
	handler := New(10, 1, func(data []byte) (pdf.Result, error) {
		return pdf.Result{Content: "## Página 1", PageCount: 1, Text: "Texto"}, nil
	})
	for _, tc := range []struct {
		body string
		code int
	}{{"%PDF-ok", 200}, {"bad", 400}, {"%PDF-1234567890", 413}} {
		req := httptest.NewRequest("POST", "/extract", bytes.NewBufferString(tc.body))
		req.Header.Set("Content-Type", "application/pdf")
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
		}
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
