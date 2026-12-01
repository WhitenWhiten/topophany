package importer

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// The static parser deliberately implements an inventory subset. Unsupported
// YAML is rejected with a rendered-JSON route instead of silently losing ports.
var errComposeSubset = errors.New("Compose YAML is outside the static inventory subset; render trusted input with docker compose config --format json and import --input -")

type yamlLine struct {
	indent int
	text   string
}
type inventoryYAML struct {
	lines      []yamlLine
	at, budget int
	anchors    map[string]any
}

func readComposeYAML(raw []byte) (composeInventory, error) {
	p := inventoryYAML{anchors: map[string]any{}, budget: 50000}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if len(line) > 8192 || len(p.lines) >= 50000 {
			return composeInventory{}, errComposeSubset
		}
		line = composeLine(line)
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		if text == "---" {
			if len(p.lines) > 0 {
				return composeInventory{}, errComposeSubset
			}
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if strings.Contains(line[:indent], "\t") || line[indent] == '\t' {
			return composeInventory{}, errComposeSubset
		}
		p.lines = append(p.lines, yamlLine{indent, text})
	}
	if len(p.lines) == 0 {
		return composeInventory{}, errComposeSubset
	}
	value, err := p.block(p.lines[0].indent, 0)
	if err != nil || p.at != len(p.lines) {
		return composeInventory{}, errComposeSubset
	}
	root, ok := value.(map[string]any)
	if !ok {
		return composeInventory{}, errComposeSubset
	}
	// Includes, extends and reset/override tags require the Compose implementation.
	if root["include"] != nil {
		return composeInventory{}, errComposeSubset
	}
	services, ok := root["services"].(map[string]any)
	if !ok || len(services) > 1024 {
		return composeInventory{}, errComposeSubset
	}
	result := composeInventory{Services: map[string]composeService{}}
	for name, v := range services {
		service, ok := v.(map[string]any)
		if !ok {
			return result, errComposeSubset
		}
		if service["extends"] != nil {
			return result, errComposeSubset
		}
		var ports []any
		if service["ports"] != nil {
			ports, ok = service["ports"].([]any)
			if !ok || len(ports) > 128 {
				return result, errComposeSubset
			}
		}
		item := composeService{}
		for _, port := range ports {
			budget := 8192
			if !boundedInventoryValue(port, &budget, 0) {
				return result, errComposeSubset
			}
			b, e := json.Marshal(port)
			if e != nil {
				return result, e
			}
			item.Ports = append(item.Ports, b)
		}
		result.Services[name] = item
	}
	return result, nil
}
func (p *inventoryYAML) block(indent, depth int) (any, error) {
	if depth > 64 || p.budget <= 0 {
		return nil, errComposeSubset
	}
	if p.at >= len(p.lines) {
		return map[string]any{}, nil
	}
	if strings.HasPrefix(p.lines[p.at].text, "- ") {
		result := []any{}
		for p.at < len(p.lines) && p.lines[p.at].indent == indent && strings.HasPrefix(p.lines[p.at].text, "- ") {
			text := strings.TrimSpace(p.lines[p.at].text[2:])
			p.at++
			p.budget--
			if _, _, pair := composePair(text); pair && !strings.HasPrefix(text, "{") {
				// A sequence mapping starts on the dash's line and continues two
				// columns later. Reuse the map parser with that first logical line.
				p.at--
				p.lines[p.at] = yamlLine{indent + 2, text}
				v, e := p.block(indent+2, depth+1)
				if e != nil {
					return nil, e
				}
				result = append(result, v)
			} else {
				v, e := p.value(text, indent, depth+1)
				if e != nil {
					return nil, e
				}
				result = append(result, v)
			}
		}
		return result, nil
	}
	result := map[string]any{}
	explicit := map[string]bool{}
	for p.at < len(p.lines) && p.lines[p.at].indent == indent && !strings.HasPrefix(p.lines[p.at].text, "- ") {
		key, text, pair := composePair(p.lines[p.at].text)
		if !pair || key == "" || explicit[key] {
			return nil, errComposeSubset
		}
		p.at++
		p.budget--
		if p.budget < 0 {
			return nil, errComposeSubset
		}
		v, e := p.value(text, indent, depth+1)
		if e != nil {
			return nil, e
		}
		if key == "<<" {
			explicit[key] = true
			sources := []any{v}
			if sequence, ok := v.([]any); ok {
				sources = sequence
			}
			for _, source := range sources {
				m, ok := source.(map[string]any)
				if !ok {
					return nil, errComposeSubset
				}
				for k, v := range m {
					p.budget--
					if p.budget < 0 {
						return nil, errComposeSubset
					}
					if _, exists := result[k]; !exists {
						result[k] = v
					}
				}
			}
		} else {
			result[key] = v
			explicit[key] = true
		}
	}
	return result, nil
}
func (p *inventoryYAML) value(text string, indent, depth int) (any, error) {
	if depth > 64 {
		return nil, errComposeSubset
	}
	anchor := ""
	if strings.HasPrefix(text, "&") {
		parts := strings.SplitN(text, " ", 2)
		anchor = strings.TrimPrefix(parts[0], "&")
		text = ""
		if len(parts) == 2 {
			text = strings.TrimSpace(parts[1])
		}
		if anchor == "" || p.anchors[anchor] != nil {
			return nil, errComposeSubset
		}
	}
	var value any
	var err error
	switch {
	case text == "":
		if p.at < len(p.lines) && (p.lines[p.at].indent > indent || p.lines[p.at].indent == indent && strings.HasPrefix(p.lines[p.at].text, "- ")) {
			value, err = p.block(p.lines[p.at].indent, depth+1)
		} else {
			value = map[string]any{}
		}
	case strings.HasPrefix(text, "*"):
		var ok bool
		value, ok = p.anchors[strings.TrimPrefix(text, "*")]
		if !ok {
			return nil, errComposeSubset
		}
	case strings.HasPrefix(text, "["):
		if !strings.HasSuffix(text, "]") {
			return nil, errComposeSubset
		}
		values, e := composeFlowItems(text[1 : len(text)-1])
		if e != nil {
			return nil, e
		}
		list := []any{}
		for _, part := range values {
			v, e := p.value(strings.TrimSpace(part), indent, depth+1)
			if e != nil {
				return nil, e
			}
			list = append(list, v)
		}
		value = list
	case strings.HasPrefix(text, "{"):
		if json.Unmarshal([]byte(text), &value) != nil {
			return nil, errComposeSubset
		}
	case strings.HasPrefix(text, "!") || strings.HasPrefix(text, "|") || strings.HasPrefix(text, ">"):
		return nil, errComposeSubset
	default:
		value = composeScalar(text)
	}
	if err != nil {
		return nil, err
	}
	if anchor != "" {
		p.anchors[anchor] = value
	}
	return value, nil
}
func composeFlowItems(text string) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var quote byte
	depth, start := 0, 0
	var result []string
	for i := 0; i < len(text); i++ {
		c := text[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '[', '{':
			depth++
		case ']', '}':
			depth--
		case ',':
			if depth == 0 {
				result = append(result, text[start:i])
				start = i + 1
			}
		}
	}
	if quote != 0 || depth != 0 {
		return nil, errComposeSubset
	}
	return append(result, text[start:]), nil
}

func composeLine(raw string) string {
	var quote byte
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
		} else if c == '#' && (i == 0 || raw[i-1] == ' ' || raw[i-1] == '\t') {
			return strings.TrimRight(raw[:i], " \t\r")
		} else if c == '\'' || c == '"' {
			quote = c
		}
	}
	return strings.TrimRight(raw, " \t\r")
}

func composePair(raw string) (string, string, bool) {
	var quote byte
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if quote != 0 {
			if c == '\\' && quote == '"' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if c == ':' && (i == len(raw)-1 || raw[i+1] == ' ' || raw[i+1] == '\t') {
			return composeScalar(strings.TrimSpace(raw[:i])), strings.TrimSpace(raw[i+1:]), true
		}
	}
	return "", "", false
}

func composeScalar(raw string) string {
	if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
		return strings.ReplaceAll(raw[1:len(raw)-1], "''", "'")
	}
	if len(raw) > 0 && raw[0] == '"' {
		if value, err := strconv.Unquote(raw); err == nil {
			return value
		}
	}
	return raw
}

// Alias trees are cheap to parse but can expand exponentially during JSON
// conversion. Bound the materialized inventory before marshaling anything.
func boundedInventoryValue(value any, budget *int, depth int) bool {
	*budget--
	if *budget < 0 || depth > 64 {
		return false
	}
	switch v := value.(type) {
	case map[string]any:
		for _, child := range v {
			if !boundedInventoryValue(child, budget, depth+1) {
				return false
			}
		}
	case []any:
		for _, child := range v {
			if !boundedInventoryValue(child, budget, depth+1) {
				return false
			}
		}
	}
	return true
}
