package config

import "errors"

// Keep offsets and line endings intact for the JSON decoder's diagnostics.
// Slashes in quoted strings are part of the original value.
func stripJSONComments(raw []byte) error {
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '"':
			for i++; i < len(raw) && raw[i] != '"'; i++ {
				if raw[i] == '\\' {
					i++
				}
			}
		case '/':
			if i+1 >= len(raw) {
				continue
			}
			start := i
			switch raw[i+1] {
			case '/':
				for i += 2; i < len(raw) && raw[i] != '\n'; i++ {
				}
			case '*':
				for i += 2; i+1 < len(raw) && (raw[i] != '*' || raw[i+1] != '/'); i++ {
				}
				if i+1 >= len(raw) {
					return errors.New("unterminated JSON block comment")
				}
				i += 2
			default:
				continue
			}
			for at := start; at < i; at++ {
				if raw[at] != '\n' && raw[at] != '\r' {
					raw[at] = ' '
				}
			}
			i--
		}
	}
	return nil
}
