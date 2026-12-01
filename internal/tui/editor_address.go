package tui

import (
	"errors"
	"maps"
	"slices"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func (m *Model) addressMenu() {
	addresses := m.Edit.Config.Addresses
	names := slices.Sorted(maps.Keys(addresses))
	items := []menuItem{{key: "a", label: m.ui("Add address")}}
	for _, name := range names {
		items = append(items, menuItem{label: name, hint: addresses[name]})
	}
	m.modal = &modal{kind: "menu", title: m.ui("Address registry"), items: items, pick: func(i int) string {
		if i == 0 {
			m.openForm("address", "")
			return ""
		}
		id := names[i-1]
		m.modal = &modal{kind: "menu", title: id, items: []menuItem{{key: "e", label: "Edit"}, {key: "d", label: "Delete"}}, pick: func(action int) string {
			switch action {
			case 0:
				m.openForm("address", id)
			case 1:
				m.confirmDelete("address", id)
			}
			return ""
		}}
		return ""
	}}
}

func (m *Model) addressForm(f *Form, id string, idField func(string)) {
	idField(id)
	f.add("Address", m.Edit.Config.Addresses[id], fText, "Literal IP, hostname, host:port, CIDR or URL").maxRunes = 2048
	f.commit = func(c *model.Config) error {
		name := f.val("ID")
		if _, exists := c.Addresses[name]; id == "" && exists {
			return errors.New("address name is already used")
		}
		if c.Addresses == nil {
			c.Addresses = make(map[string]string)
		}
		c.Addresses[name] = f.val("Address")
		return nil
	}
}
