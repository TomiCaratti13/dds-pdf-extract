package pdf

import (
	"os"
	"strings"
	"testing"
)

func TestRealPDF(t *testing.T) {
	data, err := os.ReadFile("testdata/text.pdf")
	if err != nil {
		t.Fatal(err)
	}
	result, err := Extract(data)
	if err != nil {
		t.Fatal(err)
	}
	if result.PageCount != 2 || !strings.Contains(result.Text, "First page") || !strings.Contains(result.Text, "Second page") || !strings.Contains(result.Content, "## Página 2") {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.HasImages || result.ImageCount != 0 {
		t.Fatalf("expected no images in text.pdf, got: %+v", result)
	}
}

func TestPDFWithEmbeddedImageDetection(t *testing.T) {
	data, err := os.ReadFile("testdata/text.pdf")
	if err != nil {
		t.Fatal(err)
	}
	// Simula objeto XObject de imagen embebida en el binario PDF
	withImage := append([]byte{}, data...)
	withImage = append(withImage, []byte("\n% /Type /XObject /Subtype /Image\n")...)
	result, err := Extract(withImage)
	if err != nil {
		t.Fatal(err)
	}
	if !result.HasImages || result.ImageCount != 1 {
		t.Fatalf("expected 1 embedded image detected, got HasImages=%v ImageCount=%d", result.HasImages, result.ImageCount)
	}
}

func TestInvalidPDF(t *testing.T) {
	if _, err := Extract([]byte("%PDF-corrupt")); err == nil {
		t.Fatal("corrupt PDF accepted")
	}
}
