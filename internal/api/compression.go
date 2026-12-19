package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

var jsonCompressors = sync.Pool{New: func() any {
	z, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return z
}}

// Reuse working memory across viewer responses. The caller owns the returned
// bytes and the pooled writer retains no response buffer.
func compressJSON(raw []byte) []byte {
	if len(raw) < 1024 {
		return nil
	}
	var buf bytes.Buffer
	z := jsonCompressors.Get().(*gzip.Writer)
	z.Reset(&buf)
	_, _ = z.Write(raw)
	_ = z.Close()
	z.Reset(io.Discard)
	jsonCompressors.Put(z)
	if buf.Len() >= len(raw) {
		return nil
	}
	return buf.Bytes()
}

// Examine every field line without building a list of encodings. An
// explicit refusal wins even if a wildcard or another line allowed gzip.
func acceptsGzip(header http.Header) bool {
	gzip, wildcard := false, false
	for _, line := range header.Values("Accept-Encoding") {
		for part := range strings.SplitSeq(line, ",") {
			name, params, _ := strings.Cut(part, ";")
			name = strings.TrimSpace(name)
			switch {
			case strings.EqualFold(name, "gzip"):
				if !positiveQuality(params) {
					return false
				}
				gzip = true
			case name == "*":
				wildcard = positiveQuality(params)
			}
		}
	}
	return gzip || wildcard
}

func positiveQuality(params string) bool {
	seen := false
	for param := range strings.SplitSeq(params, ";") {
		key, value, ok := strings.Cut(strings.TrimSpace(param), "=")
		if !strings.EqualFold(strings.TrimSpace(key), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if seen || !ok || err != nil || !(q > 0 && q <= 1) {
			return false
		}
		seen = true
	}
	return true
}
