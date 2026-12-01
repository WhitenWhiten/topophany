package importer

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// Read the service/ports block of a Compose file. Values outside the inventory
// are ignored. Anchors, includes and environment substitutions are never
// resolved. Rendered JSON remains available for expanded Compose documents.
func readComposeYAML(raw []byte) (composeInventory, error) {
	data := composeInventory{Services: map[string]composeService{}}
	var service string
	var long map[string]string
	serviceIndent, propertyIndent, portsIndent, lines := -1, -1, -1, 0
	services := false
	add := func(value any) error {
		s := data.Services[service]
		if len(s.Ports) >= 128 {
			return errors.New("Compose port budget exceeded")
		}
		b, err := json.Marshal(value)
		if err != nil {
			return err
		}
		s.Ports = append(s.Ports, b)
		data.Services[service] = s
		return nil
	}
	flush := func() error {
		if long == nil {
			return nil
		}
		err := add(long)
		long = nil
		return err
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		lines++
		if lines > 50000 || len(line) > 8192 {
			return data, errors.New("Compose YAML line budget exceeded")
		}
		line = composeLine(line)
		text := strings.TrimSpace(line)
		if text == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if line[indent] == '\t' {
			return data, errors.New("Compose YAML indentation must use spaces")
		}
		key, value, pair := composePair(text)
		item := strings.HasPrefix(text, "- ")
		if indent == 0 {
			if err := flush(); err != nil {
				return data, err
			}
			services = pair && key == "services" && value == ""
			service, serviceIndent, propertyIndent, portsIndent = "", -1, -1, -1
			continue
		}
		if !services {
			continue
		}
		if serviceIndent == -1 {
			serviceIndent = indent
		}
		if indent == serviceIndent {
			if err := flush(); err != nil {
				return data, err
			}
			service, propertyIndent, portsIndent = "", -1, -1
			if pair && key != "<<" && key != "" && !strings.HasPrefix(key, "*") {
				service = key
				if _, exists := data.Services[service]; exists || len(data.Services) >= 1024 {
					return data, errors.New("duplicate or excessive Compose services")
				}
				data.Services[service] = composeService{}
			}
			continue
		}
		if service == "" || indent < serviceIndent {
			continue
		}
		if propertyIndent == -1 {
			propertyIndent = indent
		}
		if indent == propertyIndent && pair && !item {
			if err := flush(); err != nil {
				return data, err
			}
			portsIndent = -1
			if key == "ports" {
				portsIndent = indent
				if strings.HasPrefix(value, "[") {
					var ports []json.RawMessage
					if json.Unmarshal([]byte(value), &ports) == nil && len(ports) <= 128 {
						data.Services[service] = composeService{Ports: ports}
					}
				}
			}
			continue
		}
		if portsIndent < 0 || indent < portsIndent {
			continue
		}
		if item {
			if err := flush(); err != nil {
				return data, err
			}
			value = strings.TrimSpace(text[2:])
			if k, v, ok := composePair(value); ok {
				long = map[string]string{k: composeScalar(v)}
			} else if err := add(composeScalar(value)); err != nil {
				return data, err
			}
		} else if long != nil && pair && (key == "host_ip" || key == "published" || key == "target" || key == "protocol") {
			long[key] = composeScalar(value)
		}
	}
	return data, flush()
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
	for i, c := range raw {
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
