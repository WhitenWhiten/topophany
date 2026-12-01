package tui

import (
	"errors"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func (m *Model) toggleCheckPaused(id string) {
	paused := false
	err := m.Edit.Apply(func(c *model.Config) error {
		for i := range c.Checks {
			x := &c.Checks[i]
			if x.ID == id {
				x.Disabled = !x.Disabled
				paused = x.Disabled
				return nil
			}
		}
		return errors.New("check disappeared from the draft")
	})
	if err != nil {
		m.say(m.editorError(err.Error()), true)
		return
	}
	m.rebuild()
	verb := "Enabled "
	if paused {
		verb = "Paused "
	}
	m.say(m.uiFormat(verb+"%s in the draft (u undo · ^S save)", id), false)
}

func (m *Model) renameForm(kind, id string) {
	f := &Form{kind: kind, orig: id, title: m.uiFormat("Rename %s %s", m.entityKind(kind), id)}
	f.add("ID", id, fText, "References in this topology will follow the new ID")
	f.commit = func(c *model.Config) error {
		return renameEntity(c, kind, id, f.val("ID"))
	}
	m.modal = &modal{kind: "form", title: f.title, form: f}
}

func renameEntity(c *model.Config, kind, old, next string) error {
	if !config.ID(next) || old == next {
		return errors.New("enter a different valid ID")
	}
	found := false
	rename := func(id *string) {
		if *id == old {
			*id, found = next, true
		}
	}
	reference := func(ref *string) {
		if *ref == old {
			*ref = next
		}
	}
	references := func(refs []string) {
		for i := range refs {
			reference(&refs[i])
		}
	}
	switch kind {
	case "node":
		for i := range c.Nodes {
			rename(&c.Nodes[i].ID)
			reference(&c.Nodes[i].Parent)
		}
		for i := range c.Endpoints {
			reference(&c.Endpoints[i].Node)
			references(c.Endpoints[i].Via)
		}
		for i := range c.Services {
			reference(&c.Services[i].Node)
		}
		for i := range c.Observers {
			reference(&c.Observers[i].Node)
		}
		for i := range c.Links {
			reference(&c.Links[i].From)
			reference(&c.Links[i].To)
		}
		for i := range c.Paths {
			p := &c.Paths[i]
			references(p.Nodes)
			for j := range p.Proxies {
				reference(&p.Proxies[j].Node)
			}
		}
		for i := range c.Checks {
			if b := c.Checks[i].External; b != nil {
				reference(&b.Node)
			}
		}
	case "link":
		for i := range c.Links {
			rename(&c.Links[i].ID)
		}
		for i := range c.Paths {
			references(c.Paths[i].Links)
		}
		for i := range c.Checks {
			reference(&c.Checks[i].Link)
		}
	case "endpoint":
		for i := range c.Endpoints {
			rename(&c.Endpoints[i].ID)
		}
		for i := range c.Services {
			references(c.Services[i].Endpoints)
		}
		for i := range c.Checks {
			reference(&c.Checks[i].Endpoint)
		}
	case "application":
		for i := range c.Applications {
			rename(&c.Applications[i].ID)
		}
		for i := range c.Services {
			reference(&c.Services[i].Application)
		}
		for i := range c.Checks {
			reference(&c.Checks[i].Application)
		}
	case "service":
		for i := range c.Services {
			rename(&c.Services[i].ID)
			references(c.Services[i].DependsOn)
		}
		for i := range c.Checks {
			reference(&c.Checks[i].Service)
		}
	case "observer":
		for i := range c.Observers {
			rename(&c.Observers[i].ID)
		}
		for i := range c.Endpoints {
			reference(&c.Endpoints[i].Observer)
		}
		for i := range c.Paths {
			reference(&c.Paths[i].Observer)
		}
		for i := range c.Checks {
			reference(&c.Checks[i].Observer)
		}
		for i := range c.Sources {
			reference(&c.Sources[i].Observer)
		}
	case "path":
		for i := range c.Paths {
			rename(&c.Paths[i].ID)
			references(c.Paths[i].Candidates)
			references(c.Paths[i].DependsOn)
		}
		for i := range c.Checks {
			reference(&c.Checks[i].Path)
		}
		for i := range c.Sources {
			reference(&c.Sources[i].Path)
		}
	case "check":
		for i := range c.Checks {
			rename(&c.Checks[i].ID)
		}
		for i := range c.Nodes {
			references(c.Nodes[i].ResourceChecks)
		}
	case "source":
		for i := range c.Sources {
			rename(&c.Sources[i].ID)
		}
		for i := range c.Checks {
			if b := c.Checks[i].External; b != nil {
				reference(&b.Source)
			}
		}
	}
	if !found {
		return errors.New("entity disappeared from the draft")
	}
	return nil
}
