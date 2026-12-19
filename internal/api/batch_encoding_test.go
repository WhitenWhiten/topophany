package api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestCompressedBatchAdmissionAndFraming(t *testing.T) {
	s, handler, b := fixture(t)
	info := request(handler, "GET", "/v1/worker", workerToken, "", nil)
	if info.Code != 200 || info.Header().Get(model.BatchEncodingHeader) != "gzip" {
		t.Fatal(info.Code, info.Header())
	}
	if denied := request(handler, "GET", "/v1/worker", viewerToken, "", nil); denied.Code != 403 || denied.Header().Get(model.BatchEncodingHeader) != "" {
		t.Fatal("advertised on rejection")
	}
	encode := func(raw []byte) []byte {
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		if _, err := z.Write(raw); err != nil {
			t.Fatal(err)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return bytes.Clone(buf.Bytes())
	}
	raw := payload(t, b)
	valid := encode(raw)
	badCRC := bytes.Clone(valid)
	badCRC[len(badCRC)-8] ^= 1
	post := func(body []byte, token string, encodings ...string) int {
		r := httptest.NewRequest("POST", "/v1/observations", bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		for _, name := range encodings {
			r.Header.Add("Content-Encoding", name)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if post(valid, viewerToken, "gzip") != http.StatusForbidden {
		t.Fatal("role check changed")
	}
	for name, bad := range map[string][]byte{
		"truncated": valid[:len(valid)-1], "checksum": badCRC,
		"suffix":        append(bytes.Clone(valid), ' '),
		"second-member": append(bytes.Clone(valid), encode(nil)...),
		"over-limit":    encode(append(bytes.Clone(raw), bytes.Repeat([]byte(" "), model.MaxBatchBytes-len(raw)+1)...)),
		"duplicate":     encode(bytes.Replace(raw, []byte("{"), []byte(`{"project":"lab",`), 1)),
	} {
		if code := post(bad, workerToken, "gzip"); code != 400 {
			t.Error(name, code)
		}
	}
	if post(valid, workerToken, "gzip", "gzip") != 400 || post(raw, workerToken, "br") != 400 {
		t.Fatal("ambiguous content encoding accepted")
	}
	if rows, _ := s.Store.View(); len(rows) != 0 {
		t.Fatal("rejected body admitted evidence")
	}
	exact := encode(append(bytes.Clone(raw), bytes.Repeat([]byte(" "), model.MaxBatchBytes-len(raw))...))
	if post(exact, workerToken, "GZip") != 202 || post(raw, workerToken, "identity") != 202 {
		t.Fatal("valid batch rejected")
	}
	if rows, _ := s.Store.View(); len(rows) != 1 || rows[0].ID != b.Observations[0].ID {
		t.Fatal("observation identity or deduplication changed")
	}
}

func TestBatchWireLimitPrecedesBodyRead(t *testing.T) {
	for _, encoding := range []string{"identity", "gzip"} {
		body := bytes.NewReader([]byte("unread"))
		r := httptest.NewRequest("POST", "/v1/observations", io.NopCloser(body))
		r.Header.Set("Content-Encoding", encoding)
		r.ContentLength = model.MaxBatchBytes + 1
		if err := decodeBatch(r, &model.Batch{}); err == nil || body.Len() != 6 {
			t.Fatal("read excess body", encoding)
		}
	}
}
