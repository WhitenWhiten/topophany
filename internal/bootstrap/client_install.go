package bootstrap

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

// The installer calls this under both installation and credentials locks.
// Incoming profiles stay scoped to the reviewed project. The rollback copy
// still records the exact previous file, including its formatting.
func mergeClientInstall(m Manifest, b *verified, path string) error {
	var incoming client.Credentials
	if err := secure.Decode(bytes.NewReader(b.files["credentials.json"]), &incoming, 1<<20); err != nil || incoming.Validate() != nil {
		return errors.New("invalid reviewed client credential profiles")
	}
	for _, p := range incoming.Profiles {
		if p.Project != m.Project {
			return errors.New("reviewed credential profile belongs to another project")
		}
	}
	current, err := client.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		if profiles, listErr := client.ListProfiles(path); listErr == nil && len(profiles) == 0 {
			return nil
		}
		// Older installs allowed replacing a malformed file and kept its
		// bytes for rollback. Recognizable JSON may be from a newer client,
		// so changing an unsupported schema remains an explicit decision.
		if raw, readErr := secure.PrivateRead(path); readErr == nil && !json.Valid(raw) {
			return nil
		}
		return errors.New("existing client credentials cannot be safely merged")
	}
	if oldCA, ok := b.files["ca.pem"]; ok {
		caPath := filepath.Join(m.InstallDir, "ca.pem")
		for _, p := range current.Profiles {
			for _, ep := range p.Servers {
				if filepath.Clean(ep.CAFile) == caPath {
					data, err := secure.ReadBounded(caPath, 1<<20)
					if err != nil || !bytes.Equal(data, oldCA) {
						return errors.New("legacy bundle would replace a shared client CA; regenerate the bundle")
					}
				}
			}
		}
	}
	names := make([]string, 0, len(incoming.Profiles))
	for name := range incoming.Profiles {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		p := incoming.Profiles[name]
		key := clientProfileName(current.Profiles, name, p.Project)
		if existing, found := current.Profiles[key]; found {
			for _, ep := range p.Servers {
				existing, err = existing.WithServer(ep)
				if err != nil {
					return err
				}
			}
			p = existing
		}
		current.Profiles[key] = p
		if name == incoming.Active {
			current.Active = key
		}
	}
	raw, err := json.MarshalIndent(current, "", "  ")
	if err != nil || len(raw) >= 1<<20 {
		return errors.New("merged client credentials exceed the file budget")
	}
	b.files["credentials.json"] = append(raw, '\n')
	return nil
}

func clientProfileName(profiles map[string]client.Profile, name, project string) string {
	if p, ok := profiles[name]; !ok || p.Project == project {
		return name
	}
	if p, ok := profiles[project]; !ok || p.Project == project {
		return project
	}
	for i := 2; ; i++ {
		key := fmt.Sprintf("%s-%d", project[:min(88, len(project))], i)
		if p, ok := profiles[key]; !ok || p.Project == project {
			return key
		}
	}
}
