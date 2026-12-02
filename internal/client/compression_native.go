//go:build !js

package client

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
)

type gzipTransport struct{ inner *http.Transport }

func (t gzipTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Accept-Encoding", "gzip")
	resp, err := t.inner.RoundTrip(r)
	if err != nil || !strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		return resp, err
	}
	wireLimit := int64(model.MaxSnapshotBytes + 1)
	if resp.StatusCode >= 300 {
		wireLimit = 4097 // worker errors carry at most 4 KiB of diagnostics
	}
	resp.Body = &gzipBody{original: resp.Body, compressed: io.LimitReader(resp.Body, wireLimit)}
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("Content-Length")
	resp.ContentLength = -1
	resp.Uncompressed = true
	return resp, nil
}

func (t gzipTransport) CloseIdleConnections() { t.inner.CloseIdleConnections() }

type gzipBody struct {
	original   io.ReadCloser
	compressed io.Reader
	reader     *gzip.Reader
	err        error
}

// Defer even the gzip header read until the caller consumes the body. An
// invalid encoding cannot hide the HTTP status that was already received.
func (b *gzipBody) Read(p []byte) (int, error) {
	if b.reader == nil && b.err == nil {
		b.reader, b.err = gzip.NewReader(b.compressed)
	}
	if b.err != nil {
		return 0, b.err
	}
	return b.reader.Read(p)
}

func (b *gzipBody) Close() error { return b.original.Close() }
