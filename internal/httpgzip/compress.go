// Package httpgzip shares bounded JSON compression across workers and viewers.
package httpgzip

import (
	"bytes"
	"compress/gzip"
	"io"
	"sync"
	"time"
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
	z := jsonCompressors.Get().(*gzip.Writer)
	compressed := smaller(raw, z)
	jsonCompressors.Put(z)
	return compressed
}

func smaller(raw []byte, z *gzip.Writer) []byte {
	var buf bytes.Buffer
	z.Reset(&buf)
	_, _ = z.Write(raw)
	_ = z.Close()
	z.Reset(io.Discard)
	if buf.Len() >= len(raw) {
		return nil
	}
	return buf.Bytes()
}

// Unlike on-demand viewer responses, worker uploads can span multiple GC
// cycles between batches. Keep one compact encoder for all destinations.
// No network operation or queue access happens while holding this lock.
type uploadEncoder struct {
	mu     sync.Mutex
	writer *gzip.Writer
	last   time.Time
	idle   *time.Timer
}

var uploads uploadEncoder

// SmallerUpload trades a little more CPU per compression for a smaller,
// bounded workspace. The caller owns the returned bytes.
func SmallerUpload(raw []byte) []byte {
	return uploads.encode(raw)
}

func (e *uploadEncoder) encode(raw []byte) []byte {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.writer == nil {
		// Level 2 avoids the extra fast-match table used by BestSpeed.
		e.writer, _ = gzip.NewWriterLevel(io.Discard, 2)
		e.idle = time.AfterFunc(time.Minute, e.expire)
	}
	out := smaller(raw, e.writer)
	e.last = time.Now()
	return out
}

func (e *uploadEncoder) expire() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if remaining := time.Minute - time.Since(e.last); remaining > 0 {
		e.idle.Reset(remaining)
		return
	}
	e.writer, e.idle = nil, nil
}
