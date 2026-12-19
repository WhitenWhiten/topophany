// Package httpgzip shares bounded JSON compression across workers and viewers.
package httpgzip

import (
	"bytes"
	"compress/gzip"
	"io"
	"sync"
)

var jsonCompressors = sync.Pool{New: func() any {
	z, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return z
}}

// Smaller compresses a JSON body when doing so saves bytes. The caller owns
// the result and the pooled writer retains no response buffer.
func Smaller(raw []byte) []byte {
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
