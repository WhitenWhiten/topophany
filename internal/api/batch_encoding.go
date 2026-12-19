package api

import (
	"bufio"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

var errBatchEncoding = errors.New("invalid observation batch encoding")

// decodeBatch runs only after worker authorization, admission and the body
// deadline. Both the encoded request and its single JSON value must fit.
func decodeBatch(r *http.Request, b *model.Batch) error {
	if r.ContentLength > model.MaxBatchBytes {
		return errBatchEncoding
	}
	encodings := r.Header.Values("Content-Encoding")
	if len(encodings) == 0 || len(encodings) == 1 && strings.EqualFold(encodings[0], "identity") {
		return secure.Decode(r.Body, b, model.MaxBatchBytes)
	}
	if len(encodings) != 1 || !strings.EqualFold(encodings[0], "gzip") {
		return errBatchEncoding
	}
	// A ByteReader leaves any bytes after the first member visible. Do not
	// traverse concatenated members or accept a valid prefix with a suffix.
	wire := &io.LimitedReader{R: r.Body, N: model.MaxBatchBytes + 1}
	buffer := bufio.NewReader(wire)
	z, err := gzip.NewReader(buffer)
	if err != nil {
		return errBatchEncoding
	}
	defer z.Close()
	z.Multistream(false)
	raw, err := io.ReadAll(io.LimitReader(z, model.MaxBatchBytes+1))
	if err != nil || len(raw) > model.MaxBatchBytes {
		return errBatchEncoding
	}
	if _, err := buffer.ReadByte(); err != io.EOF || wire.N == 0 {
		return errBatchEncoding
	}
	return secure.DecodeBytes(raw, b, model.MaxBatchBytes)
}
