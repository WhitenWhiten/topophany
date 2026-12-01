// Package promtext reads bounded samples in the classic Prometheus text format.
package promtext

import (
	"bytes"
	"iter"
	"strings"
)

const Budget = 1 << 20

const (
	maxMetricLabels    = 32
	maxMetricLabelName = 64
	MaxLabelValue      = 256
)

type Sample struct {
	Name   string
	Labels map[string]string
	Value  []byte
}

// Samples visits selected names in wire order. Value aliases the supplied
// body. Comments, optional timestamps and exemplars do not enter the sample.
func Samples(body []byte, selected func(string) bool) iter.Seq[Sample] {
	return func(yield func(Sample) bool) {
		if len(body) > Budget {
			return
		}
		for line := range bytes.SplitSeq(body, []byte{'\n'}) {
			name, offset, ok := sampleName(line)
			if !ok || !selected(name) {
				continue
			}
			labels, value, ok := sampleValue(line, offset)
			if ok && !yield(Sample{Name: name, Labels: labels, Value: value}) {
				return
			}
		}
	}
}

// sampleName reads the family name and returns the index after it, so an
// unwanted line can be skipped before its labels are parsed.
func sampleName(line []byte) (string, int, bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	start := i
	for i < len(line) && metricNameChar(line[i]) {
		i++
	}
	if i == start || i-start > 128 {
		return "", 0, false
	}
	return string(line[start:i]), i, true
}

// sampleValue reads the optional label block with escaped quotes and
// backslashes and the sample's value token. A trailing timestamp is ignored.
// The line's remaining text is never kept.
func sampleValue(line []byte, i int) (map[string]string, []byte, bool) {
	labels := map[string]string{}
	if i < len(line) && line[i] == '{' {
		var ok bool
		if i, ok = parseLabels(line, i+1, labels); !ok {
			return nil, nil, false
		}
	}
	if i >= len(line) || line[i] != ' ' && line[i] != '\t' {
		return nil, nil, false
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	start := i
	for i < len(line) && line[i] != ' ' && line[i] != '\t' && line[i] != '\r' {
		i++
	}
	if i == start {
		return nil, nil, false
	}
	return labels, line[start:i], true
}

// parseLabels reads `name="value",...}` from i and returns the index after
// the closing brace. Only the escapes Prometheus defines are accepted;
// anything else makes the whole line unreadable, so no partial label set is
// trusted.
func parseLabels(line []byte, i int, out map[string]string) (int, bool) {
	if i < len(line) && line[i] == '}' {
		return i + 1, true
	}
	for {
		if len(out) >= maxMetricLabels {
			return 0, false
		}
		start := i
		for i < len(line) && labelNameChar(line[i]) {
			i++
		}
		if i == start || i >= len(line) || line[i] != '=' {
			return 0, false
		}
		name := string(line[start:i])
		i++
		if i >= len(line) || line[i] != '"' {
			return 0, false
		}
		i++
		var value strings.Builder
		closed := false
		for i < len(line) {
			c := line[i]
			if c == '"' {
				i++
				closed = true
				break
			}
			if c == '\\' {
				i++
				if i >= len(line) || value.Len() >= MaxLabelValue {
					return 0, false
				}
				switch line[i] {
				case '\\':
					value.WriteByte('\\')
				case '"':
					value.WriteByte('"')
				case 'n':
					value.WriteByte('\n')
				default:
					return 0, false
				}
				i++
				continue
			}
			if value.Len() >= MaxLabelValue {
				return 0, false
			}
			value.WriteByte(c)
			i++
		}
		if !closed || len(name) > maxMetricLabelName {
			return 0, false
		}
		if _, duplicate := out[name]; duplicate {
			return 0, false
		}
		out[name] = value.String()
		if i >= len(line) {
			return 0, false
		}
		switch line[i] {
		case ',':
			i++
		case '}':
			return i + 1, true
		default:
			return 0, false
		}
	}
}

func metricNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == ':'
}

func labelNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}
