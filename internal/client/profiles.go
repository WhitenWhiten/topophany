package client

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

// LockCredentials keeps settings writers from publishing changes over each
// other. The installer takes this lock before reading its rollback copy.
func LockCredentials(path string) (func() error, error) {
	if err := secure.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	return secure.Lock(path + ".edit.lock")
}

func EditCredentials(path string, change func(*Credentials) error) error {
	unlock, err := LockCredentials(path)
	if err != nil {
		return err
	}
	defer unlock()
	c, err := readCredentials(path)
	if errors.Is(err, os.ErrNotExist) {
		c = Credentials{Schema: 1, Profiles: map[string]Profile{}}
	} else if err != nil {
		return err
	}
	if err := validateEditableCredentials(c); err != nil {
		return err
	}
	if err = change(&c); err != nil {
		return err
	}
	if err = validateEditableCredentials(c); err != nil {
		return err
	}
	return Save(path, c)
}

func validateEditableCredentials(c Credentials) error {
	if c.Schema == 1 && len(c.Profiles) == 0 && c.Active == "" {
		return nil
	}
	return c.Validate()
}

// WithServer updates a verified address within its existing replica and
// preserves the priority and other addresses in a saved profile.
func (p Profile) WithServer(ep Endpoint) (Profile, error) {
	p.Servers = slices.Clone(p.Servers)
	address := strings.TrimRight(ep.URL, "/")
	for i, old := range p.Servers {
		matches := func(other string) bool { return strings.TrimRight(other, "/") == address }
		if !matches(old.URL) && !slices.ContainsFunc(old.AlternateURLs, matches) {
			continue
		}
		if old.CollectorID != "" && ep.CollectorID != "" && old.CollectorID != ep.CollectorID {
			return p, errors.New("collector identity differs from the saved address")
		}
		if ep.CollectorID == "" {
			ep.CollectorID = old.CollectorID
		}
		added := ep.AlternateURLs
		ep.URL = old.URL
		ep.AlternateURLs = slices.Clone(old.AlternateURLs)
		for _, alias := range added {
			if alias != ep.URL && !slices.Contains(ep.AlternateURLs, alias) {
				ep.AlternateURLs = append(ep.AlternateURLs, alias)
			}
		}
		p.Servers[i] = ep
		return p, p.Validate()
	}
	p.Servers = append(p.Servers, ep)
	return p, p.Validate()
}

// ProfileSummary is connection metadata safe to expose to profile pickers.
type ProfileSummary struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	Active  bool   `json:"active"`
}

// ListProfiles reads the same private, bounded file as Load, without resolving
// tokens, validating connections or contacting collectors. Discovery accepts
// empty profiles and projects; Load still requires a usable saved connection.
// The active profile comes first, then names in lexical order, at most 64.
func ListProfiles(path string) ([]ProfileSummary, error) {
	c, err := readCredentials(path)
	if err != nil {
		return nil, err
	}
	if c.Schema != 1 {
		return nil, errors.New("invalid credential schema")
	}
	out := []ProfileSummary{}
	if len(c.Profiles) == 0 {
		return out, nil
	}
	if !config.ID(c.Active) {
		return nil, errors.New("invalid active profile")
	}
	if _, ok := c.Profiles[c.Active]; !ok {
		return nil, errors.New("active profile missing")
	}
	names := make([]string, 0, len(c.Profiles))
	for name, p := range c.Profiles {
		if !config.ID(name) || p.Project != "" && !config.ID(p.Project) {
			return nil, errors.New("invalid profile name or project")
		}
		if name != c.Active {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	names = append([]string{c.Active}, names...)
	for _, name := range names[:min(64, len(names))] {
		out = append(out, ProfileSummary{Name: name, Project: c.Profiles[name].Project, Active: name == c.Active})
	}
	return out, nil
}
