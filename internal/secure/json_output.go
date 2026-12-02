package secure

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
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
	var out strings.Builder
	out.Grow(len(raw))
	for _, r := range string(raw) {
		if r != '\n' && unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			fmt.Fprintf(&out, "\\u%04x", r)
		} else {
			out.WriteRune(r)
		}
	}
	return []byte(out.String()), nil
}
