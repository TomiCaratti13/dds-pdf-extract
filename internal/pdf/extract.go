package pdf

import (
	"bytes"
	"fmt"
	"github.com/gen2brain/go-fitz"
	"strings"
)

type Result struct {
	Content    string `json:"content"`
	PageCount  int    `json:"page_count"`
	Text       string `json:"text"`
	HasImages  bool   `json:"has_images"`
	ImageCount int    `json:"image_count"`
}

// countPDFImages detecta objetos de imagen embebidos (/Subtype /Image) en memoria
// sin decodificar ni rasterizar buffers de píxeles (evita picos de CPU/RAM y archivos temporales).
func countPDFImages(data []byte) int {
	count := bytes.Count(data, []byte("/Subtype /Image"))
	count += bytes.Count(data, []byte("/Subtype/Image"))
	return count
}

func Extract(data []byte) (Result, error) {
	doc, err := fitz.NewFromMemory(data)
	if err != nil {
		return Result{}, err
	}
	defer doc.Close()

	imageCount := countPDFImages(data)
	hasImages := imageCount > 0

	pages := make([]string, 0, doc.NumPage())
	markdown := make([]string, 0, doc.NumPage())
	for i := 0; i < doc.NumPage(); i++ {
		text, err := doc.Text(i)
		if err != nil {
			return Result{}, err
		}
		text = strings.TrimSpace(text)
		pages = append(pages, text)
		if text == "" && hasImages {
			markdown = append(markdown, fmt.Sprintf("## Página %d\n\n> *[Imagen embebida detectada sin capa de texto (sin OCR)]*", i+1))
		} else {
			markdown = append(markdown, fmt.Sprintf("## Página %d\n\n%s", i+1, text))
		}
	}
	return Result{
		Content:    strings.Join(markdown, "\n\n"),
		PageCount:  doc.NumPage(),
		Text:       strings.TrimSpace(strings.Join(pages, "\n")),
		HasImages:  hasImages,
		ImageCount: imageCount,
	}, nil
}
