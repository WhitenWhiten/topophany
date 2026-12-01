package importer

import (
	"errors"
	"net"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

type sshDirective struct {
	key      string
	args     []string
	includes []sshDirective
}
type sshLoader struct {
	remaining, files, directives int
	base                         string
	stack                        map[string]bool
	sources                      []string
}

func sshWords(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	var quote rune
	escaped, started := false, false
	for _, c := range line {
		if escaped {
			word.WriteRune(c)
			escaped = false
			started = true
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				word.WriteRune(c)
			}
			started = true
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			started = true
			continue
		}
		if c == '#' {
			break
		}
		if c == ' ' || c == '\t' || c == '\r' || (c == '=' && (len(words) == 0 || len(words) == 1 && !started)) {
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
			continue
		}
		word.WriteRune(c)
		started = true
	}
	if quote != 0 || escaped {
		return nil, errors.New("invalid quoted SSH directive")
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}
func parseSSH(raw []byte) ([]sshDirective, error) {
	var result []sshDirective
	for i, line := range strings.Split(string(raw), "\n") {
		if i >= 10000 {
			return nil, errors.New("SSH line budget exceeded")
		}
		words, err := sshWords(line)
		if err != nil {
			return nil, err
		}
		if len(words) < 2 {
			continue
		}
		result = append(result, sshDirective{key: strings.ToLower(words[0]), args: words[1:]})
	}
	return result, nil
}
func (l *sshLoader) load(file string, depth int) ([]sshDirective, error) {
	if depth > 16 || l.files >= 128 {
		return nil, errors.New("SSH Include depth/file budget exceeded")
	}
	resolved, err := filepath.EvalSymlinks(file)
	if err != nil {
		return nil, err
	}
	if l.stack[resolved] {
		return nil, errors.New("SSH Include cycle")
	}
	l.stack[resolved] = true
	defer delete(l.stack, resolved)
	l.files++
	raw, err := readSource(file, l.remaining)
	if err != nil {
		return nil, err
	}
	l.remaining -= len(raw)
	l.sources = append(l.sources, string(raw))
	directives, err := parseSSH(raw)
	if err != nil {
		return nil, err
	}
	l.directives += len(directives)
	if l.directives > 50000 {
		return nil, errors.New("SSH aggregate directive budget exceeded")
	}
	for i := range directives {
		d := &directives[i]
		if d.key != "include" {
			continue
		}
		for _, pattern := range d.args {
			if strings.ContainsAny(pattern, "%$") {
				continue
			}
			if strings.HasPrefix(pattern, "~/") {
				home, e := os.UserHomeDir()
				if e != nil {
					return nil, e
				}
				pattern = filepath.Join(home, pattern[2:])
			}
			// Relative includes use the selected root config directory, including
			// when nested includes are stored in subdirectories.
			if !filepath.IsAbs(pattern) {
				pattern = filepath.Join(l.base, pattern)
			}
			files, e := filepath.Glob(pattern)
			if e != nil {
				return nil, errors.New("invalid SSH Include glob")
			}
			for _, included := range files {
				entries, e := l.load(included, depth+1)
				if e != nil {
					return nil, e
				}
				d.includes = append(d.includes, entries...)
			}
		}
	}
	return directives, nil
}
func sshMatches(patterns []string, alias string) bool {
	positive := false
	for _, group := range patterns {
		for _, pattern := range strings.Split(group, ",") {
			negative := strings.HasPrefix(pattern, "!")
			pattern = strings.TrimPrefix(pattern, "!")
			match, err := path.Match(strings.ToLower(pattern), strings.ToLower(alias))
			if err != nil {
				return false
			}
			if match && negative {
				return false
			}
			positive = positive || match
		}
	}
	return positive
}
func sshCondition(args []string, host, alias string) (bool, bool) {
	active, known := true, true
	for i := 0; i < len(args); i++ {
		key := strings.ToLower(args[i])
		neg := strings.HasPrefix(key, "!")
		key = strings.TrimPrefix(key, "!")
		matched, decidable := false, true
		switch key {
		case "all":
			matched = true
		case "host", "originalhost":
			i++
			if i >= len(args) {
				return false, false
			}
			value := host
			if key == "originalhost" {
				value = alias
			}
			matched = sshMatches([]string{args[i]}, value)
		case "exec", "user", "localuser", "localnetwork", "tagged":
			i++
			if i >= len(args) {
				return false, false
			}
			decidable = false
		case "canonical", "final":
			decidable = false
		default:
			return false, false
		}
		if !decidable {
			known = false
			continue
		}
		if neg {
			matched = !matched
		}
		active = active && matched
	}
	// A false deterministic predicate makes the conjunction false regardless
	// of unknown predicates, including exec; no command needs to run.
	if !active {
		return false, true
	}
	return active, known
}
func (r *Result) ssh(raw []byte, directives []sshDirective) error {
	var err error
	if directives == nil {
		directives, err = parseSSH(raw)
		if err != nil {
			return err
		}
	}
	aliases := []string{}
	seen := map[string]bool{}
	var collect func([]sshDirective)
	collect = func(ds []sshDirective) {
		for _, d := range ds {
			if d.key == "host" {
				for _, alias := range d.args {
					key := strings.ToLower(alias)
					if hostOK(alias) && !seen[key] {
						seen[key] = true
						aliases = append(aliases, alias)
					}
				}
			}
			collect(d.includes)
		}
	}
	collect(directives)
	if len(aliases) > 1024 {
		return errors.New("SSH host budget exceeded")
	}
	for _, alias := range aliases {
		node := r.node("ssh", alias)
		r.service(node, alias)
		values := map[string]string{}
		uncertain := map[string]bool{}
		active, known := true, true
		var evaluate func([]sshDirective)
		evaluate = func(ds []sshDirective) {
			for _, d := range ds {
				switch d.key {
				case "host":
					active, known = sshMatches(d.args, alias), true
				case "match":
					host := values["hostname"]
					if host == "" {
						host = alias
					}
					active, known = sshCondition(d.args, host, alias)
					if !known {
						r.warn("ssh_match_condition_not_evaluated")
					}
				case "include":
					if !known {
						r.warn("ssh_include_condition_requires_manual_review")
						uncertain["hostname"] = true
						continue
					}
					if active {
						if d.includes == nil {
							r.warn("ssh_include_not_resolved")
						}
						evaluate(d.includes)
					}
				case "hostname", "port", "proxycommand", "proxyjump":
					key := d.key
					if key == "proxycommand" || key == "proxyjump" {
						key = "proxy"
					}
					if values[key] != "" {
						continue
					}
					if !known {
						uncertain[key] = true
						continue
					}
					if active {
						values[key] = d.args[0]
					}
				}
			}
		}
		evaluate(directives)
		host, port, proxy := values["hostname"], values["port"], values["proxy"]
		if host == "" {
			host = alias
		}
		host = strings.ReplaceAll(host, "%h", alias)
		if port == "" {
			port = "22"
		}
		n, e := strconv.Atoi(port)
		if len(uncertain) > 0 || proxy != "" && !strings.EqualFold(proxy, "none") || !hostOK(host) || e != nil || n < 1 || n > 65535 {
			r.warn("ssh_target_requires_manual_route_review")
			continue
		}
		r.check(node, "SSH banner "+alias, net.JoinHostPort(host, port), "ssh-banner")
	}
	return nil
}
