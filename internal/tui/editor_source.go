package tui

import (
	"errors"
	"fmt"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func (m *Model) sourceMenu() {
	sources := m.Edit.Config.Sources
	items := []menuItem{{key: "a", label: m.ui("Add source")}}
	for _, s := range sources {
		items = append(items, menuItem{label: s.ID, hint: s.Adapter})
	}
	m.modal = &modal{kind: "menu", title: m.ui("External sources"), items: items, pick: func(i int) string {
		if i == 0 {
			m.openForm("source", "")
			return ""
		}
		id := sources[i-1].ID
		m.modal = &modal{kind: "menu", title: id, items: []menuItem{{key: "e", label: "Edit"}, {key: "d", label: "Delete"}, {key: "I", label: "Rename ID"}}, pick: func(action int) string {
			switch action {
			case 0:
				m.openForm("source", id)
			case 1:
				m.confirmDelete("source", id)
			case 2:
				m.renameForm("source", id)
			}
			return ""
		}}
		return ""
	}}
}

func (m *Model) sourceForm(f *Form, id string, idField func(string), observers []string) {
	c := m.Edit.Config
	s := model.Source{}
	if len(observers) > 1 {
		s.Observer = observers[1]
	}
	for _, candidate := range c.Sources {
		if candidate.ID == id {
			s = candidate
			break
		}
	}
	idField(s.ID)
	f.add("Name", s.Name, fText, "")
	f.add("Adapter", s.Adapter, fText, "E.g. beszel, komari, cf-server-monitor, nezha or uptime-kuma")
	f.add("Observer", s.Observer, fChoice, "Executor for the source and its bindings", observers...)
	f.add("Target", s.Target, fText, "Dashboard base URL or address reference").maxRunes = model.MaxSourceTarget
	f.add("Credential environment", s.CredentialEnv, fText, "Environment variable holding the credential")
	f.add("Path", s.Path, fChoice, "Proxy path for source requests", optional(ids(c.Paths, func(p model.Path) string { return p.ID }))...)
	f.add("Bind IP", s.BindIP, fText, "Local address used to initiate the connection")
	f.add("Resolve IP", s.ResolveIP, fText, "Pinned dial address")
	f.add("Server name", s.ServerName, fText, "Certificate hostname and SNI override")
	f.add("CA file", s.CAFile, fText, "Trusted CA PEM on the executor")
	f.add("Interval s", numStr(s.IntervalSeconds), fInt, "Blank uses 60 seconds")
	f.add("Timeout s", numStr(s.TimeoutSeconds), fInt, "Blank uses 8 seconds")
	f.add("Stale s", numStr(s.StaleSeconds), fInt, "Blank uses three intervals")
	f.add("Response bytes", numStr(int(s.MaxResponseBytes)), fInt, "Maximum response size per request")
	f.add("Max pages", numStr(s.MaxPages), fInt, "Maximum requests per collection")
	f.add("Max objects", numStr(s.MaxObjects), fInt, "Maximum objects per collection")
	f.add("Report bytes", numStr(s.MaxReportBytes), fInt, "Maximum normalized report size")
	f.add("Notes", s.Notes, fText, "")
	f.commit = func(c *model.Config) error {
		next := s
		next.ID, next.Name, next.Notes = f.val("ID"), f.val("Name"), f.val("Notes")
		next.Adapter, next.Observer, next.Target, next.CredentialEnv = f.val("Adapter"), f.val("Observer"), f.val("Target"), f.val("Credential environment")
		next.Path, next.BindIP, next.ResolveIP = f.val("Path"), f.val("Bind IP"), f.val("Resolve IP")
		next.ServerName, next.CAFile = f.val("Server name"), f.val("CA file")
		var responseBytes int
		nums := []*int{&next.IntervalSeconds, &next.TimeoutSeconds, &next.StaleSeconds, &responseBytes,
			&next.MaxPages, &next.MaxObjects, &next.MaxReportBytes}
		for i, label := range []string{"Interval s", "Timeout s", "Stale s", "Response bytes", "Max pages", "Max objects", "Report bytes"} {
			v, err := f.num(label)
			if err != nil {
				return err
			}
			*nums[i] = v
		}
		next.MaxResponseBytes = int64(responseBytes)
		sources, err := upsert(c.Sources, id, next, func(s model.Source) string { return s.ID })
		if err != nil {
			return err
		}
		c.Sources = sources
		for i := range c.Checks {
			check := &c.Checks[i]
			if check.External != nil && check.External.Source == id {
				check.Observer = next.Observer
				check.IntervalSeconds, check.TimeoutSeconds, check.StaleSeconds = 0, 0, 0
			}
		}
		return nil
	}
}

func externalFields(f *Form, binding *model.ExternalBinding, sources []model.Source, nodes []string, external func(*Form) bool) {
	b := model.ExternalBinding{Report: model.ReportTypeResource, MaxAgeSeconds: 180}
	if binding != nil {
		b = *binding
	}
	f.add("Source", b.Source, fChoice, "Configured external source. Use S to manage sources.", optional(ids(sources, func(s model.Source) string { return s.ID }))...).when = external
	f.add("External object", b.Object, fText, "Stable upstream object ID").when = external
	f.add("External report", b.Report, fChoice, "Type of upstream evidence", model.ReportTypeResource, model.ReportTypeStatus).when = external
	f.add("External node", b.Node, fChoice, "Node described by the report", optional(nodes)...).when = external
	f.add("Max age seconds", numStr(b.MaxAgeSeconds), fInt, "Upstream report freshness limit").when = external
	resource := func(f *Form) bool { return external(f) && f.val("External report") == model.ReportTypeResource }
	f.add("Primary disk", b.PrimaryDisk, fText, "Stable upstream disk ID").when = resource
	f.add("Resource assertions", editorJSON(b.Assertions), fText, "JSON with cpu_percent_max, memory_percent_max or disk_percent_max").when = resource
}

func commitExternalFields(f *Form, c *model.Config, check *model.Check) error {
	b := &model.ExternalBinding{
		Source: f.val("Source"), Object: f.val("External object"), Report: f.val("External report"),
		Node: f.val("External node"), PrimaryDisk: f.val("Primary disk"),
	}
	var err error
	b.MaxAgeSeconds, err = f.num("Max age seconds")
	if err != nil {
		return err
	}
	if err := parseEditorJSON(f.val("Resource assertions"), &b.Assertions); err != nil {
		return fmt.Errorf("resource assertions: %w", err)
	}
	for _, s := range c.Sources {
		if s.ID == b.Source {
			check.Observer = s.Observer
			check.External = b
			return nil
		}
	}
	return errors.New("select a configured external source")
}
