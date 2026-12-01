package tui

import (
	"testing"

	"github.com/WhitenWhiten/topophany/internal/config"
)

func TestRegressionEditorAvailabilityScope(t *testing.T) {
	m, _ := editorModel(t)
	check := &m.Edit.Config.Checks[0]
	check.AvailabilityScope = "remote"
	if err := config.Validate(m.Edit.Config); err != nil {
		t.Fatal(err)
	}
	m.openForm("check", check.ID)
	form := m.modal.form
	form.get("Availability scope").value = "user_entry"
	if err := m.Edit.Apply(form.commit); err != nil {
		t.Fatal(err)
	}
	if got := m.Edit.Config.Checks[0].AvailabilityScope; got != "user_entry" {
		t.Fatalf("HTTP scope edit lost: %q", got)
	}
	m.openForm("check", m.Edit.Config.Checks[0].ID)
	form = m.modal.form
	form.get("Kind").value = "tcp"
	form.get("Target").value = "127.0.0.1:443"
	if err := m.Edit.Apply(form.commit); err != nil {
		t.Errorf("scoped HTTP -> TCP with a valid host:port: %v", err)
	}
	if got := m.Edit.Config.Checks[0].AvailabilityScope; got != "" {
		t.Fatalf("non-HTTP check retained scope %q", got)
	}
}
