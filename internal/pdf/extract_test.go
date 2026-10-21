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
}

func TestInvalidPDF(t *testing.T) {
	if _, err := Extract([]byte("%PDF-corrupt")); err == nil {
		t.Fatal("corrupt PDF accepted")
	}
}
