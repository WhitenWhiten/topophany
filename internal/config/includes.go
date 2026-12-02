package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

const topologyBytes = 4 << 20
const maxTopologyFiles = 32
const maxIncludeDepth = 8

type topologyDocument struct {
	model.Config
	Includes []string `json:"includes,omitempty"`
}

func decodeTopologyDocument(r io.Reader, budget int64) (doc topologyDocument, read int64, err error) {
	data, err := io.ReadAll(io.LimitReader(r, budget+1))
	if err != nil {
		return doc, 0, err
	}
	if int64(len(data)) > budget {
		return doc, 0, errors.New("topology exceeds the combined 4 MiB budget")
	}
	if err := stripJSONComments(data); err != nil {
		return doc, 0, err
	}
	if err := secure.JSONBudget(data); err != nil {
		return doc, 0, err
	}
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return doc, 0, errors.New("topology needs a JSON object")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&doc); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			// Go versions differ on whether they include the name of the
			// embedded Go field in a JSON type diagnostic.
			field := *typeErr
			field.Field = strings.TrimPrefix(field.Field, "Config.")
			err = &field
		}
		if quoted, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			if name, parseErr := strconv.Unquote(quoted); parseErr == nil && ID(name) {
				err = underField(name, err)
			}
		}
		return doc, 0, fmt.Errorf("invalid topology JSON: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return doc, 0, errors.New("topology must contain one JSON object")
	}
	return doc, int64(len(data)), nil
}

// Decode handles self-contained topology data. Includes require a local file
// root and cannot be followed from a signed or transferred topology.
func Decode(r io.Reader) (model.Config, error) {
	doc, _, err := decodeTopologyDocument(r, topologyBytes)
	if err != nil {
		return doc.Config, err
	}
	if len(doc.Includes) > 0 {
		return doc.Config, errors.New("topology includes require loading a local file")
	}
	Defaults(&doc.Config)
	return doc.Config, Validate(doc.Config)
}

func Load(filename string) (model.Config, error) {
	metadata, err := os.Lstat(filename)
	if err != nil {
		return model.Config{}, err
	}
	target := metadata
	if metadata.Mode()&os.ModeSymlink != 0 {
		target, err = os.Stat(filename)
		if err != nil {
			return model.Config{}, err
		}
	}
	if !target.Mode().IsRegular() {
		return model.Config{}, errors.New("topology must be a regular file")
	}
	f, err := os.Open(filename)
	if err != nil {
		return model.Config{}, err
	}
	defer f.Close()
	doc, n, err := readTopologyFile(f, target, topologyBytes)
	if err != nil {
		return model.Config{}, err
	}
	if !metadata.Mode().IsRegular() && (HasLiteralSecret(doc.Config) || len(doc.Includes) > 0) {
		return model.Config{}, errors.New("topology with secrets or includes must be a regular non-symlink file")
	}
	if len(doc.Includes) > 0 {
		root, err := os.OpenRoot(filepath.Dir(filename))
		if err != nil {
			return doc.Config, err
		}
		defer root.Close()
		l := topologyIncludes{root: root, remaining: topologyBytes - n, seen: map[string]bool{filepath.Base(filename): true}, config: &doc.Config}
		if err := l.load(doc.Includes, ".", 0); err != nil {
			return model.Config{}, err
		}
	}
	Defaults(&doc.Config)
	return doc.Config, Validate(doc.Config)
}

// Apply the byte budget and any credential permissions to the same open file
// that supplied the document, including fragments opened beneath an os.Root.
func readTopologyFile(f *os.File, expected os.FileInfo, budget int64) (topologyDocument, int64, error) {
	current, err := f.Stat()
	if err != nil {
		return topologyDocument{}, 0, err
	}
	if !current.Mode().IsRegular() || !os.SameFile(expected, current) || current.Size() > budget {
		return topologyDocument{}, 0, errors.New("topology file changed while opening or exceeds the combined 4 MiB budget")
	}
	doc, n, err := decodeTopologyDocument(f, budget)
	if err == nil && HasLiteralSecret(doc.Config) {
		err = secure.CheckPrivateFile(f)
	}
	if err != nil {
		return topologyDocument{}, 0, err
	}
	return doc, n, nil
}

// RequireStandaloneTopology protects single-file edits from flattening the
// modular topology and losing its include directives.
func RequireStandaloneTopology(raw []byte) error {
	doc, _, err := decodeTopologyDocument(bytes.NewReader(raw), topologyBytes)
	if err != nil {
		return err
	}
	if len(doc.Includes) != 0 {
		return errors.New("edit the modular topology in its constituent files or save the result to a new file")
	}
	return nil
}

type topologyIncludes struct {
	root      *os.Root
	remaining int64
	seen      map[string]bool
	config    *model.Config
}

func (l *topologyIncludes) load(includes []string, base string, depth int) error {
	if len(includes) == 0 {
		return nil
	}
	if len(includes) >= maxTopologyFiles || depth >= maxIncludeDepth {
		return errors.New("topology exceeds the include count or depth budget")
	}
	for _, include := range includes {
		local := filepath.FromSlash(include)
		if len(include) > 512 || strings.ContainsAny(include, "\\:") || !filepath.IsLocal(local) ||
			filepath.Clean(local) != local || include == "." || secure.Text(include) != include {
			return errors.New("includes must name clean paths within the topology directory")
		}
		name := filepath.Join(base, local)
		info, err := l.root.Lstat(name)
		if err != nil {
			return err
		}
		if info.IsDir() {
			if err := l.directory(name, depth); err != nil {
				return err
			}
		} else if err := l.file(name, info, depth); err != nil {
			return err
		}
	}
	return nil
}

func (l *topologyIncludes) directory(name string, depth int) error {
	f, err := l.root.Open(name)
	if err != nil {
		return err
	}
	entries, err := f.ReadDir(257)
	f.Close()
	if err != nil && err != io.EOF {
		return err
	}
	if len(entries) > 256 {
		return errors.New("topology include directory exceeds 256 entries")
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		nameInDir := entry.Name()
		if ext := filepath.Ext(nameInDir); ext != ".json" && ext != ".jsonc" {
			continue
		}
		path := filepath.Join(name, nameInDir)
		info, err := l.root.Lstat(path)
		if err != nil {
			return err
		}
		if err := l.file(path, info, depth); err != nil {
			return err
		}
	}
	return nil
}

func (l *topologyIncludes) file(name string, info os.FileInfo, depth int) error {
	if !info.Mode().IsRegular() {
		return errors.New("topology fragments must be regular non-symlink files")
	}
	if l.seen[name] || len(l.seen) >= maxTopologyFiles {
		return errors.New("repeated topology fragment or include budget exceeded")
	}
	l.seen[name] = true
	f, err := l.root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	doc, n, err := readTopologyFile(f, info, l.remaining)
	if err != nil {
		return fmt.Errorf("include %q: %w", name, err)
	}
	l.remaining -= n
	if err := mergeTopologyFragment(l.config, doc.Config); err != nil {
		return fmt.Errorf("include %q: %w", name, err)
	}
	return l.load(doc.Includes, filepath.Dir(name), depth+1)
}

func mergeTopologyFragment(c *model.Config, f model.Config) error {
	if f.Schema != 0 && f.Schema != c.Schema || f.Project != "" && f.Project != c.Project {
		return errors.New("topology fragment must share the root schema and project")
	}
	if len(f.Addresses) > 0 && c.Addresses == nil {
		c.Addresses = map[string]string{}
	}
	for id, value := range f.Addresses {
		if _, exists := c.Addresses[id]; exists {
			return fmt.Errorf("duplicate address definition %q", id)
		}
		c.Addresses[id] = value
	}
	c.Applications = append(c.Applications, f.Applications...)
	c.Nodes = append(c.Nodes, f.Nodes...)
	c.Endpoints = append(c.Endpoints, f.Endpoints...)
	c.Services = append(c.Services, f.Services...)
	c.Observers = append(c.Observers, f.Observers...)
	c.Links = append(c.Links, f.Links...)
	c.Paths = append(c.Paths, f.Paths...)
	c.Checks = append(c.Checks, f.Checks...)
	c.Sources = append(c.Sources, f.Sources...)
	return nil
}
