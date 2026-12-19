package secure

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"unicode"
	"unicode/utf8"
)

func marshalJSON(v any, indent string) ([]byte, error) {
	if indent == "" {
		return json.Marshal(v)
	}
	return json.MarshalIndent(v, "", indent)
}

// MarshalJSONFile produces a newline-terminated document within the byte and
// structural limits its reader enforces. Check before replacing a usable file.
func MarshalJSONFile(v any, indent string, limit int) ([]byte, error) {
	raw, err := marshalJSON(v, indent)
	if err != nil {
		return nil, err
	}
	if len(raw) >= limit {
		return nil, errors.New("JSON file exceeds size limit")
	}
	if err := JSONBudget(raw); err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// MarshalJSON preserves JSON string values while escaping terminal control
// and bidi runes which encoding/json otherwise writes literally. An empty
// indent selects compact output; callers own framing and the final byte budget.
func MarshalJSON(v any, indent string) ([]byte, error) {
	raw, err := marshalJSON(v, indent)
	if err != nil {
		return nil, err
	}
	// Most output needs no extra escaping. Keep the original bytes until
	// the first replacement and copy unchanged spans in bulk thereafter.
	var out []byte
	start := 0
	for i := 0; i < len(raw); {
		if c := raw[i]; c >= ' ' && c < 0x7f || c == '\n' {
			i++
			continue
		}
		r, size := utf8.DecodeRune(raw[i:])
		invalid := r == utf8.RuneError && size == 1
		if invalid || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			if out == nil {
				out = make([]byte, 0, len(raw)+6)
			}
			out = append(out, raw[start:i]...)
			if invalid {
				out = utf8.AppendRune(out, utf8.RuneError)
			} else {
				// All control and bidi control code points fit one JSON escape.
				out = append(out, '\\', 'u')
				out = hex.AppendEncode(out, []byte{byte(r >> 8), byte(r)})
			}
			start = i + size
		}
		i += size
	}
	if out == nil {
		return raw, nil
	}
	return append(out, raw[start:]...), nil
}
