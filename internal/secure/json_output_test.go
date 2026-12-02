package secure

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestJSONFileLimitIncludesFinalNewline(t *testing.T) {
	for _, indent := range []string{"", "  "} {
		record := []string{"one", "two"}
		raw, err := MarshalJSONFile(record, indent, 1024)
		if err != nil || len(raw) == 0 || raw[len(raw)-1] != '\n' {
			t.Fatal("missing JSON line", err)
		}
		if got, err := MarshalJSONFile(record, indent, len(raw)); err != nil || !bytes.Equal(got, raw) {
			t.Fatal("exact size did not fit", err)
		}
		if _, err := MarshalJSONFile(record, indent, len(raw)-1); err == nil {
			t.Fatal("file exceeded its reader's limit")
		}
	}
}

func TestMarshalJSONPreservesValuesAndEscapesControls(t *testing.T) {
	value := strings.Repeat("\u009b\u202e\x7f", 32) + "中文\n"
	for _, indent := range []string{"", "  "} {
		raw, err := MarshalJSON(map[string]string{"id": value}, indent)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range []rune{'\u009b', '\u202e', '\x7f'} {
			if bytes.ContainsRune(raw, r) {
				t.Fatalf("raw control: %q", raw)
			}
		}
		var decoded map[string]string
		if err := json.Unmarshal(raw, &decoded); err != nil || decoded["id"] != value {
			t.Fatalf("roundtrip: %v %q", err, decoded)
		}
		if len(raw) <= len(value) {
			t.Fatal("output budget must include escape expansion")
		}
	}
	if _, err := MarshalJSON(make(chan int), ""); err == nil {
		t.Fatal("unsupported value accepted")
	}
}
