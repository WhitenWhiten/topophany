package tui

import (
	"encoding/base64"
	"strings"
	"unicode/utf8"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func (m *Model) clipboardMenu() {
	row, ok := m.selectedRow()
	if !ok || row.Kind == "" || row.Kind == "group" {
		return
	}
	items := []menuItem{{key: "i", label: "ID"}}
	values := []string{row.ID}
	if address := m.clipboardAddress(row); address != "" {
		items = append(items, menuItem{key: "a", label: "Address"})
		values = append(values, address)
	}
	items = append(items, menuItem{key: "e", label: "Evidence summary"})
	lines := []string{row.Title, row.Kind + " " + row.ID, row.Health}
	if row.Meta != "" {
		lines = append(lines, row.Meta)
	}
	if row.Note != "" {
		lines = append(lines, row.Note)
	}
	values = append(values, strings.Join(lines, "\n"))
	m.modal = &modal{kind: "menu", title: "Copy", items: items, pick: func(i int) string {
		return "clipboard:" + values[i]
	}}
}

func (m *Model) clipboardAddress(row Row) string {
	c := m.Snapshot.Topology
	if row.Kind == "check" {
		for _, x := range c.Checks {
			if x.ID == row.ID {
				return config.PublicURL(config.Target(c, x))
			}
		}
	}
	services := map[string]bool{}
	if row.Kind == "service" {
		for _, service := range c.Services {
			if service.ID == row.ID {
				for _, id := range service.Endpoints {
					services[id] = true
				}
				break
			}
		}
	}
	var addresses []string
	for _, ep := range c.Endpoints {
		if row.Kind == "endpoint" && ep.ID == row.ID || (row.Kind == "node" || row.Kind == "server") && ep.Node == row.ID || services[ep.ID] {
			addresses = append(addresses, config.PublicURL(ep.Address))
		}
	}
	return strings.Join(addresses, "\n")
}

func clipboardSequence(value string) string {
	lines := strings.Split(value, "\n")
	for i := range lines {
		lines[i] = secure.Text(lines[i])
	}
	value = strings.Join(lines, "\n")
	if len(value) > 4096 {
		end := 4096
		for end > 0 && !utf8.RuneStart(value[end]) {
			end--
		}
		value = value[:end]
	}
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(value)) + "\a"
}
