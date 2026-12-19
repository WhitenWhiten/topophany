package secure

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"unicode"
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

func BenchmarkMarshalJSON(b *testing.B) {
	for _, tc := range []struct{ name, value string }{
		{"plain", "reported evidence"},
		{"multilingual", "运行正常 · 正常です"},
		{"escaped", "reported\u009b\u202evidence"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			rows := make([]string, 1024)
			for i := range rows {
				rows[i] = tc.value
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := MarshalJSON(rows, ""); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestMarshalJSONPreservesUnchangedSpans(t *testing.T) {
	var controls strings.Builder
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			controls.WriteRune(r)
		}
	}
	for _, value := range []string{"plain 👩‍💻 中文 �", "前" + controls.String() + "後", "\u202e\u009b"} {
		for _, indent := range []string{"", "  "} {
			record := []string{value, "plain"}
			got, err := MarshalJSON(record, indent)
			if err != nil {
				t.Fatal(err)
			}
			var decoded []string
			if err := json.Unmarshal(got, &decoded); err != nil || len(decoded) != 2 || decoded[0] != value || decoded[1] != "plain" {
				t.Fatal("JSON value changed", err)
			}
			for _, r := range string(got) {
				if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
					t.Fatalf("raw control %U", r)
				}
			}
		}
	}
	// RawMessage can carry invalid UTF-8 past the marshaler.
	got, err := MarshalJSON(json.RawMessage("\"a\xffb\""), "")
	if err != nil || string(got) != `"a�b"` {
		t.Fatal("invalid UTF-8 normalization changed", string(got), err)
	}
}
