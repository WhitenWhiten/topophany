// Package grpcwire implements a bounded uncompressed unary call over HTTP/2.
package grpcwire

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"
)

const maxMessage = 4096

var ErrMessage = errors.New("invalid unary gRPC message")

func Unary(ctx context.Context, client *http.Client, target string, message []byte) ([]byte, error) {
	if len(message) > maxMessage {
		return nil, ErrMessage
	}
	framed := make([]byte, 5, 5+len(message))
	binary.BigEndian.PutUint32(framed[1:], uint32(len(message)))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(append(framed, message...)))
	if err != nil {
		return nil, ErrMessage
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("TE", "trailers")
	if end, ok := ctx.Deadline(); ok {
		ms := min(99999999, max(1, time.Until(end).Milliseconds()))
		req.Header.Set("Grpc-Timeout", strconv.FormatInt(ms, 10)+"m")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	typ, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || resp.StatusCode != http.StatusOK || resp.ProtoMajor != 2 || typ != "application/grpc" && typ != "application/grpc+proto" {
		return nil, ErrMessage
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMessage+6))
	if err != nil {
		return nil, err
	}
	status := resp.Trailer.Values("Grpc-Status")
	if len(status) != 1 || status[0] != "0" || len(data) < 5 || len(data) > maxMessage+5 || data[0] != 0 ||
		int(binary.BigEndian.Uint32(data[1:5])) != len(data)-5 {
		return nil, ErrMessage
	}
	return data[5:], nil
}

func StringField(number uint64, value string) []byte {
	out := binary.AppendUvarint(nil, number<<3|2)
	return append(binary.AppendUvarint(out, uint64(len(value))), value...)
}

type Field struct {
	Number      uint64
	Wire        uint64
	NumberValue uint64
	Bytes       []byte
}

// Fields visits supported protobuf wire types without retaining input.
func Fields(raw []byte, yield func(Field) error) error {
	for len(raw) > 0 {
		tag, n := binary.Uvarint(raw)
		if n <= 0 || tag>>3 == 0 || tag>>3 > (1<<29)-1 {
			return ErrMessage
		}
		raw = raw[n:]
		f := Field{Number: tag >> 3, Wire: tag & 7}
		switch f.Wire {
		case 0:
			f.NumberValue, n = binary.Uvarint(raw)
			if n <= 0 {
				return ErrMessage
			}
		case 2:
			length, size := binary.Uvarint(raw)
			if size <= 0 || length > uint64(len(raw)-size) {
				return ErrMessage
			}
			n = size + int(length)
			f.Bytes = raw[size:n]
		case 1:
			n = 8
		case 5:
			n = 4
		default:
			return ErrMessage
		}
		if n > len(raw) {
			return ErrMessage
		}
		if err := yield(f); err != nil {
			return err
		}
		raw = raw[n:]
	}
	return nil
}
