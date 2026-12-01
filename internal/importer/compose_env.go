package importer

import (
	"encoding/json"
	"errors"
	"strings"
)

var errComposeVariable = errors.New("Compose port variable cannot be resolved statically")

func interpolatePort(raw json.RawMessage, env map[string]string) (json.RawMessage, error) {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	var expand func(any) (any, error)
	expand = func(v any) (any, error) {
		switch x := v.(type) {
		case string:
			return composeExpand(x, env, 0)
		case map[string]any:
			for key, item := range x {
				if key != "published" && key != "host_ip" && key != "protocol" {
					continue
				}
				next, e := expand(item)
				if e != nil {
					return nil, e
				}
				x[key] = next
			}
			return x, nil
		default:
			return v, nil
		}
	}
	result, err := expand(value)
	if err != nil {
		return nil, err
	}
	return json.Marshal(result)
}
func composeExpand(text string, env map[string]string, depth int) (string, error) {
	if depth > 16 || len(text) > 8192 {
		return "", errComposeVariable
	}
	var out strings.Builder
	nameChar := func(c byte) bool {
		return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	}
	for i := 0; i < len(text); {
		if text[i] != '$' {
			out.WriteByte(text[i])
			i++
			continue
		}
		i++
		if i == len(text) {
			return "", errComposeVariable
		}
		if text[i] == '$' {
			out.WriteByte('$')
			i++
			continue
		}
		expr := ""
		if text[i] == '{' {
			i++
			start, nested := i, 1
			for i < len(text) && nested > 0 {
				if text[i] == '{' {
					nested++
				}
				if text[i] == '}' {
					nested--
				}
				if nested > 0 {
					i++
				}
			}
			if nested != 0 {
				return "", errComposeVariable
			}
			expr = text[start:i]
			i++
		} else {
			start := i
			for i < len(text) && nameChar(text[i]) {
				i++
			}
			expr = text[start:i]
		}
		n := 0
		for n < len(expr) && nameChar(expr[n]) {
			n++
		}
		if n == 0 {
			return "", errComposeVariable
		}
		name, op := expr[:n], expr[n:]
		value, set := env[name]
		use := set
		if strings.HasPrefix(op, ":") {
			use = set && value != ""
			op = op[1:]
		}
		switch {
		case op == "":
			if !set {
				return "", errComposeVariable
			}
		case strings.HasPrefix(op, "-"):
			if !use {
				var e error
				value, e = composeExpand(op[1:], env, depth+1)
				if e != nil {
					return "", e
				}
			}
		case strings.HasPrefix(op, "+"):
			value = ""
			if use {
				var e error
				value, e = composeExpand(op[1:], env, depth+1)
				if e != nil {
					return "", e
				}
			}
		case strings.HasPrefix(op, "?"):
			if !use {
				return "", errComposeVariable
			}
		default:
			return "", errComposeVariable
		}
		out.WriteString(value)
		if out.Len() > 8192 {
			return "", errComposeVariable
		}
	}
	return out.String(), nil
}
