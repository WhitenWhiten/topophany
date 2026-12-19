package secure

import (
	"encoding/json"
	"errors"
	"unicode/utf8"
)

var (
	errJSONKey    = errors.New("invalid or duplicate JSON key")
	errJSONString = errors.New("JSON string budget exceeded")
)

// JSONBudget checks representation cost before unmarshalling into Go objects.
// Only the bounded parser stack and object keys are retained during this pass.
// Duplicate keys are rejected so validation and consumption see the same object.
func JSONBudget(raw []byte) error {
	return JSONResponseBudget(raw, 128, 4096, 32768)
}

// JSONResponseBudget counts structure without materializing every scalar as
// a Decoder.Token. Run the limits first so a compact oversized array can be
// rejected at its first excess entry. encoding/json still checks all syntax
// and requires exactly one value before we accept anything.
func JSONResponseBudget(raw []byte, maxObject, maxArray, maxContainers int) error {
	const maxDepth = 32
	type level struct {
		object bool
		count  int
		keys   map[string]bool
	}
	// A container at the maximum depth is legal only if it is empty.
	var stack [maxDepth + 1]level
	depth, entries, containers, values := 0, 0, 0, 1
	var prev byte
scan:
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		case '}', ']':
			if depth == 0 {
				break scan
			}
			depth--
			// Reuse a small key set across sibling objects. A wide object
			// must not make every subsequent clear expensive.
			if stack[depth].count > 64 {
				stack[depth].keys = nil
			} else {
				clear(stack[depth].keys)
			}
			prev = c
			continue
		}
		// Every nonempty member or element starts after its container's
		// opening delimiter or a comma. Count an object value at its key.
		var key bool
		if depth > 0 && (prev == '{' || prev == '[' || prev == ',') {
			values++
			if depth > maxDepth || values > 1000000 {
				return errors.New("JSON complexity budget exceeded")
			}
			parent := &stack[depth-1]
			parent.count++
			key = parent.object
			if key {
				if parent.count > maxObject {
					return errors.New("JSON object budget exceeded")
				}
			} else {
				entries++
				if parent.count > maxArray || entries > 262144 {
					return errors.New("JSON array budget exceeded")
				}
			}
		}
		prev = c
		switch c {
		case '{', '[':
			containers++
			if containers > maxContainers {
				return errors.New("JSON container budget exceeded")
			}
			if depth == len(stack) {
				return errors.New("JSON complexity budget exceeded")
			}
			stack[depth].object, stack[depth].count = c == '{', 0
			depth++
		case '"':
			start := i
			escaped := false
			for i++; i < len(raw) && raw[i] != '"'; i++ {
				if raw[i] == '\\' {
					escaped = true
					i++
				}
			}
			if i >= len(raw) {
				break
			}
			text, err := budgetString(raw[start:i+1], key, escaped)
			if err != nil {
				if syntax, ok := err.(*json.SyntaxError); ok {
					syntax.Offset += int64(start)
				}
				return err
			}
			if key {
				parent := &stack[depth-1]
				if parent.keys[text] {
					return errJSONKey
				}
				if parent.keys == nil {
					parent.keys = make(map[string]bool)
				}
				parent.keys[text] = true
			}
		}
	}
	if !json.Valid(raw) {
		// Preserve the standard syntax error and byte offset for diagnostics.
		return json.Unmarshal(raw, &struct{}{})
	}
	return nil
}

// budgetString returns decoded keys for duplicate detection. A string value
// needs only its decoded length. Escapes cannot expand valid UTF-8, but
// encoding/json can replace invalid bytes with a longer replacement rune.
func budgetString(quoted []byte, key, escaped bool) (string, error) {
	content := quoted[1 : len(quoted)-1]
	limit, tooLong := 4096, errJSONString
	if key {
		limit, tooLong = 128, errJSONKey
	}
	if len(content) > 6*limit { // even one byte per \uXXXX cannot fit
		return "", tooLong
	}
	if utf8.Valid(content) {
		if !key && len(content) <= limit {
			return "", nil
		}
		if !escaped {
			if len(content) > limit {
				return "", tooLong
			}
			return string(content), nil
		}
	}
	var decoded string
	if err := json.Unmarshal(quoted, &decoded); err != nil {
		return "", err
	}
	if len(decoded) > limit {
		return "", tooLong
	}
	return decoded, nil
}
