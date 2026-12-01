package tui

import (
	"regexp"
	"sort"
	"strings"
	"sync"
)

type validationTranslation struct {
	pattern      *regexp.Regexp
	words        [2]string
	verbs        []string
	literalBytes int
}

var validationFormats struct {
	sync.Once
	entries []validationTranslation
}
var validationVerb = regexp.MustCompile(`%[sdqw]`)

func validationTranslations() []validationTranslation {
	validationFormats.Do(func() {
		for original, words := range editorValidationWords {
			positions := validationVerb.FindAllStringIndex(original, -1)
			if len(positions) == 0 {
				continue
			}
			entry := validationTranslation{words: words}
			var pattern strings.Builder
			pattern.WriteString("^")
			start := 0
			for _, position := range positions {
				literal := original[start:position[0]]
				entry.literalBytes += len(literal)
				pattern.WriteString(regexp.QuoteMeta(literal))
				verb := original[position[0]:position[1]]
				entry.verbs = append(entry.verbs, verb)
				switch verb {
				case "%d":
					pattern.WriteString(`(-?[0-9]+)`)
				case "%q":
					pattern.WriteString(`("(?:[^"\\]|\\.)*")`)
				default:
					pattern.WriteString(`(.*?)`)
				}
				start = position[1]
			}
			entry.literalBytes += len(original[start:])
			pattern.WriteString(regexp.QuoteMeta(original[start:]))
			pattern.WriteString("$")
			entry.pattern = regexp.MustCompile(pattern.String())
			validationFormats.entries = append(validationFormats.entries, entry)
		}
		// Specific validations precede contextual wrappers such as check %s: %w.
		sort.Slice(validationFormats.entries, func(i, j int) bool {
			a, b := validationFormats.entries[i], validationFormats.entries[j]
			if a.literalBytes != b.literalBytes {
				return a.literalBytes > b.literalBytes
			}
			return a.pattern.String() < b.pattern.String()
		})
	})
	return validationFormats.entries
}

func (m *Model) validationText(message string) string {
	index := -1
	if m.Language == "zh" {
		index = 0
	} else if m.Language == "ja" {
		index = 1
	}
	if index < 0 {
		return message
	}
	if words, ok := editorValidationWords[message]; ok {
		return words[index]
	}
	for _, entry := range validationTranslations() {
		captures := entry.pattern.FindStringSubmatch(message)
		if captures == nil {
			continue
		}
		for i, verb := range entry.verbs {
			if verb == "%w" && len(captures[i+1]) < len(message) {
				captures[i+1] = m.editorError(captures[i+1])
			}
		}
		i := 0
		// Insert the captured display bytes directly: %q already contains the
		// original quoting; formatting it again would change the supplied value.
		return validationVerb.ReplaceAllStringFunc(entry.words[index], func(string) string { i++; return captures[i] })
	}
	return message
}
