package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/WhitenWhiten/topophany/internal/client"
)

func (a *App) profiles(args []string) error {
	if len(args) == 0 || helpFlag(args[0]) {
		_, err := fmt.Fprintln(a.Out, localizedSyntax("Usage: topo profiles list | use|show|remove NAME [--credentials FILE]"))
		return err
	}
	cmd := args[0]
	f := a.flags("profiles " + cmd)
	path, pathErr := client.DefaultPath()
	cred := f.String("credentials", path, "private client credentials")
	pos, err := parseMixed(f, args[1:])
	if err != nil {
		return err
	}
	if *cred == "" && pathErr != nil {
		return pathErr
	}
	if cmd == "list" && len(pos) == 0 {
		profiles, err := client.ListProfiles(*cred)
		if err != nil {
			return err
		}
		return printJSON(a.Out, profiles)
	}
	if len(pos) != 1 || cmd != "show" && cmd != "use" && cmd != "remove" {
		return errors.New("profiles use, show and remove take one profile name")
	}
	name := pos[0]
	if cmd == "show" {
		c, err := client.Load(*cred)
		if err != nil {
			return err
		}
		p, found := c.Profiles[name]
		if !found {
			return errors.New("profile not found")
		}
		type endpoint struct {
			URL           string   `json:"url"`
			AlternateURLs []string `json:"alternate_urls,omitempty"`
			SystemTrust   bool     `json:"system_trust"`
		}
		servers := make([]endpoint, 0, len(p.Servers))
		for _, s := range p.Servers {
			servers = append(servers, endpoint{s.URL, s.AlternateURLs, s.CAFile == ""})
		}
		return printJSON(a.Out, struct {
			client.ProfileSummary
			Servers []endpoint `json:"servers"`
		}{client.ProfileSummary{Name: name, Project: p.Project, Active: c.Active == name}, servers})
	}
	return client.EditCredentials(*cred, func(c *client.Credentials) error {
		if _, ok := c.Profiles[name]; !ok {
			return errors.New("profile not found")
		}
		if cmd == "use" {
			c.Active = name
			return nil
		}
		delete(c.Profiles, name)
		if c.Active == name {
			c.Active = ""
			if len(c.Profiles) > 0 {
				names := make([]string, 0, len(c.Profiles))
				for key := range c.Profiles {
					names = append(names, key)
				}
				c.Active = slices.Min(names)
			}
		}
		return nil
	})
}
