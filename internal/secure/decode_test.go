package secure

import (
	"encoding/json"
	"strings"
	"testing"
)

func BenchmarkDecodeBufferedJSON(b *testing.B) {
	lines := strings.Repeat(strings.Repeat("x", 1024)+"\n", 128)
	raw, err := json.Marshal(strings.Split(lines, "\n"))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	for b.Loop() {
		var values []string
		if err := DecodeBytes(raw, &values, 1<<20); err != nil {
			b.Fatal(err)
		}
	}
}

func TestDecodeBytesEnforcesStrictLimits(t *testing.T) {
	var v struct {
		Name string `json:"name"`
	}
	raw := []byte(`{"name":"hello"}`)
	if err := DecodeBytes(raw, &v, int64(len(raw)-1)); err == nil || v.Name != "" {
		t.Fatal("oversized data decoded", err)
	}
	if err := DecodeBytes(raw, &v, int64(len(raw))); err != nil || v.Name != "hello" {
		t.Fatal("input at the byte limit refused", err)
	}
	for _, bad := range []string{`{"extra":true}`, `{"name":"a","name":"b"}`, `{} []`} {
		if err := DecodeBytes([]byte(bad), &v, 1024); err == nil {
			t.Fatal("invalid buffered JSON accepted", bad)
		}
	}
}
