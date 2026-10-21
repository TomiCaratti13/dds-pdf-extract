package pdf

import (
	"fmt"
	"github.com/gen2brain/go-fitz"
	"strings"
)

type Result struct {
	Content   string `json:"content"`
	PageCount int    `json:"page_count"`
	Text      string `json:"text"`
}

func Extract(data []byte) (Result, error) {
	doc, err := fitz.NewFromMemory(data)
	if err != nil {
		return Result{}, err
	}
	defer doc.Close()
	pages := make([]string, 0, doc.NumPage())
	markdown := make([]string, 0, doc.NumPage())
	for i := 0; i < doc.NumPage(); i++ {
		text, err := doc.Text(i)
		if err != nil {
			return Result{}, err
		}
		text = strings.TrimSpace(text)
		pages = append(pages, text)
		markdown = append(markdown, fmt.Sprintf("## Página %d\n\n%s", i+1, text))
	}
	return Result{Content: strings.Join(markdown, "\n\n"), PageCount: doc.NumPage(), Text: strings.TrimSpace(strings.Join(pages, "\n"))}, nil
}
