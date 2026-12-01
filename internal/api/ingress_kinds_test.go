package api

import (
	"crypto/tls"
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

func TestIngressKindsUseTypedErrorsAndExpire(t *testing.T) {
	counter := NewIngressCounter(time.Minute)
	now := time.Now()
	counter.now = func() time.Time { return now }
	for _, tc := range []struct {
		err  error
		kind string
	}{
		{os.ErrDeadlineExceeded, "tls_timeout"},
		{io.EOF, "connection_closed"},
		{&tls.CertificateVerificationError{Err: errors.New("private reason")}, "certificate_rejected"},
		{tls.RecordHeaderError{Msg: "unknown wording"}, "invalid_tls"},
		{errors.New("EOF, certificate and timeout in arbitrary text"), "handshake_other"},
	} {
		kind := handshakeKind(tc.err)
		if kind != tc.kind {
			t.Fatalf("classified %T as %q, want %q", tc.err, kind, tc.kind)
		}
		counter.recordFailure("127.0.0.1", kind)
	}
	got := counter.Summary(now)
	if got.WindowSeconds != 60 || len(got.FailureTypes) != 5 || got.FailureTypes["tls_timeout"] != 1 || got.Failures != 5 {
		t.Fatal(got)
	}
	now = now.Add(2 * time.Minute)
	if counter.Summary(now) != nil {
		t.Fatal("types did not expire with totals")
	}
}
