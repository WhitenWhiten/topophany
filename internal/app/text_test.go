package app

import (
	"fmt"
	"io"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/view"
)

func BenchmarkTextChecksTable(b *testing.B) {
	rows := make([]view.Row, 1024)
	for i := range rows {
		rows[i] = view.Row{
			ID: fmt.Sprintf("web-%04d", i), Title: "Website · 网站", Health: "up",
			Cols: []string{"home", "http", "15 ms", "fresh", "99.9%"},
		}
	}
	w := text{w: io.Discard, language: "en"}
	b.ReportAllocs()
	for b.Loop() {
		w.rows("CHECKS", view.Checks, rows)
	}
}
