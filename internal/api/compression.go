package api

import (
	"bytes"
	"compress/gzip"
	"io"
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

// Explicit gzip rejection takes precedence over a wildcard. Invalid quality
// values never opt a caller into a representation it may not decode.
func acceptsGzip(header string) bool {
	wildcard := false
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(part, ";")
		name := strings.ToLower(strings.TrimSpace(fields[0]))
		quality := 1.0
		for _, parameter := range fields[1:] {
			key, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if strings.EqualFold(key, "q") {
				q, err := strconv.ParseFloat(value, 64)
				if !ok || err != nil || !(q >= 0 && q <= 1) {
					quality = 0
				} else {
					quality = q
				}
			}
		}
		if name == "gzip" {
			return quality > 0
		}
		if name == "*" {
			wildcard = quality > 0
		}
	}
	return wildcard
}
