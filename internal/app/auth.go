package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/api"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func (a *App) auth(args []string) error {
	if len(args) == 0 || helpFlag(args[0]) {
		_, err := fmt.Fprintln(a.Out, localizedSyntax("Usage: topo auth add --name ID --role viewer|worker|status | list | revoke ID [--auth FILE] [--config FILE]"))
		return err
	}
	command := args[0]
	f := a.flags("auth " + command)
	path := f.String("auth", "auth.json", "private collector authorization file")
	topology := f.String("config", defaultTopologyPath(), "reviewed topology for validating token scopes")
	var principal api.Principal
	var expires, products string
	if command == "add" {
		f.StringVar(&principal.Name, "name", "", "unique token name")
		f.StringVar(&principal.Role, "role", "viewer", "viewer, worker, or product status")
		f.StringVar(&principal.Observer, "observer", "", "observer scope for a worker token")
		f.StringVar(&principal.Note, "note", "", "local note for this token")
		f.StringVar(&expires, "expires-at", "", "optional expiry timestamp in RFC3339")
		f.StringVar(&products, "products", "", "comma-separated application IDs for a status token")
	}
	pos, err := parseMixed(f, args[1:])
	if err != nil {
		return err
	}
	if command != "add" && command != "list" && command != "revoke" || command == "revoke" && len(pos) != 1 || command != "revoke" && len(pos) != 0 {
		return errors.New("use auth add, auth list or auth revoke ID")
	}
	c, err := config.Load(*topology)
	if err != nil {
		return err
	}
	_, base, err := config.ReadFileVersion(*path)
	if err != nil {
		return err
	}
	value, err := api.LoadAuth(*path, c)
	if command == "add" && errors.Is(err, os.ErrNotExist) {
		value = api.Auth{Schema: 1}
	} else if err != nil {
		return err
	}
	if command == "list" {
		return printJSON(a.Out, value)
	}
	var token string
	if command == "add" {
		if !config.ID(principal.Name) {
			return errors.New("auth add requires a valid --name")
		}
		if expires != "" {
			principal.ExpiresAt, err = time.Parse(time.RFC3339, expires)
			if err != nil || !principal.ExpiresAt.After(a.now()) {
				return errors.New("--expires-at must be a future RFC3339 time")
			}
		}
		if products != "" {
			for p := range strings.SplitSeq(products, ",") {
				principal.Products = append(principal.Products, strings.TrimSpace(p))
			}
		}
		token, err = secure.Token()
		if err != nil {
			return err
		}
		principal.TokenSHA256 = secure.Hash(token)
		value.Tokens = append(value.Tokens, principal)
	} else {
		index := -1
		for i, p := range value.Tokens {
			if p.Name != pos[0] && !strings.EqualFold(p.TokenSHA256, pos[0]) {
				continue
			}
			if index != -1 {
				return errors.New("token identifier matches more than one entry")
			}
			index = i
		}
		if index < 0 {
			return errors.New("token name or hash was not found")
		}
		value.Tokens = slices.Delete(value.Tokens, index, index+1)
	}
	if err = api.ValidateAuth(value, c); err != nil {
		return err
	}
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if _, err = config.CommitFile(*path, base, append(b, '\n'), 0600); err != nil {
		return err
	}
	if command == "revoke" {
		return printJSON(a.Out, map[string]any{"revoked": pos[0], "requires_collector_reload": true})
	}
	return printJSON(a.Out, struct {
		Token  string `json:"token"`
		Name   string `json:"name"`
		Reload bool   `json:"requires_collector_reload"`
	}{token, principal.Name, true})
}
