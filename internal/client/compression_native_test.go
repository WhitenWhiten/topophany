//go:build !js

package client

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestViewerRejectionsSurviveUnreadableBodies(t *testing.T) {
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected replica request", r.URL.Path)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer backup.Close()
	for _, encoding := range []string{"identity", "gzip"} {
		t.Run(encoding, func(t *testing.T) {
			denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Encoding", encoding)
				w.Header().Set("Content-Length", "16")
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, "short")
			}))
			defer denied.Close()
			c := newClient(t, denied.URL, backup.URL)
			_, _, snapshotErr := c.Snapshot(t.Context(), "")
			_, _, historyErr := c.History(t.Context(), "check", 1)
			_, _, rollupErr := c.Rollups(t.Context(), "check", "1h", "1d")
			for _, err := range []error{snapshotErr, historyErr, rollupErr} {
				if err == nil || errors.Is(err, ErrNoCollector) || !strings.Contains(err.Error(), "authorization rejected") {
					t.Fatal("lost HTTP rejection", err)
				}
			}
			for _, event := range c.Diagnostics() {
				if event.HTTPStatus != 403 || event.Code != "authorization_rejected" {
					t.Fatal(event)
				}
			}
		})
	}
}

func TestViewerErrorReadsHaveTheirOwnBudget(t *testing.T) {
	body := strings.NewReader(strings.Repeat("x", 32<<10))
	for _, size := range []int64{-1, body.Size()} {
		body.Seek(0, io.SeekStart)
		resp := &http.Response{StatusCode: http.StatusServiceUnavailable, ContentLength: size, Body: io.NopCloser(body)}
		got, err := readViewerBody(resp, model.MaxSnapshotBytes)
		if err != nil || len(got) != 0 || body.Size()-int64(body.Len()) > 1025 {
			t.Fatal("read past error diagnostic budget", len(got), err)
		}
	}
}

type trackedViewerBody struct {
	*strings.Reader
	closed bool
}

func (b *trackedViewerBody) Close() error {
	b.closed = true
	return nil
}

func TestViewerAuthorizationClosesBodyWithoutReading(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		for _, compressed := range []bool{false, true} {
			body := &trackedViewerBody{Reader: strings.NewReader("optional diagnostic")}
			resp := &http.Response{StatusCode: status, ContentLength: body.Size(), Body: body}
			if compressed {
				resp.ContentLength = -1
				resp.Body = &gzipBody{original: body, compressed: body}
			}
			got, err := readViewerBody(resp, model.MaxSnapshotBytes)
			if err != nil || got != nil || !body.closed || int64(body.Len()) != body.Size() {
				t.Fatal("expected immediate close", status, compressed, err)
			}
		}
	}
}

func TestGzipSnapshotAndDecodedBudget(t *testing.T) {
	raw, err := json.Marshal(snapshot())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		raw     []byte
		corrupt bool
		valid   bool
	}{
		{"valid", raw, false, true},
		{"decoded-overflow", []byte(strings.Repeat(" ", model.MaxSnapshotBytes+1)), false, false},
		{"checksum", raw, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			z := gzip.NewWriter(&buf)
			if _, err := z.Write(tc.raw); err != nil {
				t.Fatal(err)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			compressed := bytes.Clone(buf.Bytes())
			if tc.corrupt {
				compressed[len(compressed)-8] ^= 1
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Accept-Encoding") != "gzip" {
					t.Error("gzip not negotiated")
				}
				w.Header().Set("Content-Encoding", "gzip")
				w.Write(compressed)
			}))
			defer srv.Close()
			c := newClient(t, srv.URL)
			_, _, err := c.Snapshot(context.Background(), "")
			if (err == nil) != tc.valid {
				t.Fatal(err)
			}
		})
	}
}

func TestViewerResponseLengthBudget(t *testing.T) {
	for _, tc := range []struct {
		length    int64
		data      string
		remaining int
		over      bool
	}{
		{5, "short", 5, true}, // headers alone decide
		{4, "four", 0, false},
		{-1, "four", 0, false},
		{-1, "longer", 1, true},
	} {
		body := &trackedViewerBody{Reader: strings.NewReader(tc.data)}
		resp := &http.Response{StatusCode: http.StatusOK, ContentLength: tc.length, Body: body}
		b, err := readViewerBody(resp, 4)
		if !body.closed || body.Len() != tc.remaining || errors.Is(err, errViewerBodyLimit) != tc.over ||
			tc.over && b != nil || !tc.over && (err != nil || string(b) != tc.data) {
			t.Fatalf("length %d: read %q, remaining %d, err %v", tc.length, b, body.Len(), err)
		}
	}
}

func TestOversizedViewerHeadersStopFailover(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := map[string]int{"/v1/snapshot": model.MaxSnapshotBytes, "/v1/history": maxHistoryBytes, "/v1/rollups": maxRollupBytes}[r.URL.Path]
		w.Header().Set("Content-Length", strconv.Itoa(limit+1))
		w.WriteHeader(http.StatusOK)
		// An incomplete body must not turn a known overrun into a retry.
	}))
	defer srv.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected failover", r.URL.Path)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer backup.Close()
	c := newClient(t, srv.URL, backup.URL)
	_, _, snapErr := c.Snapshot(t.Context(), "")
	_, _, historyErr := c.History(t.Context(), "check", 1)
	_, _, rollupErr := c.Rollups(t.Context(), "check", "1h", "1d")
	for _, err := range []error{snapErr, historyErr, rollupErr} {
		if err == nil || errors.Is(err, ErrNoCollector) || !strings.Contains(err.Error(), "budget exceeded") {
			t.Fatal(err)
		}
	}
}
