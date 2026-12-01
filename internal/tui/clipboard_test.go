package tui

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
)

func TestTerminalClipboardOffersRedactedAddressAndEncodesText(t *testing.T) {
	m := previewModel(t)
	m.nativeTerminal = true
	m.setTab(tabChecks)
	m.Selected = slices.IndexFunc(m.Rows(), func(r Row) bool { return r.Kind == "check" })
	row, ok := m.selectedRow()
	if !ok {
		t.Fatal("expected a selectable check")
	}
	for i := range m.Snapshot.Topology.Checks {
		if m.Snapshot.Topology.Checks[i].ID == row.ID {
			m.Snapshot.Topology.Checks[i].Target = "https://example.invalid/?token=private"
		}
	}
	m.Key("y")
	if got := m.Key("a"); got != "clipboard:https://example.invalid/?redacted" {
		t.Fatalf("address action was absent or unredacted: %q", got)
	}
	sequence := clipboardSequence("safe\x1b\u202e\ntext")
	body := strings.TrimSuffix(strings.TrimPrefix(sequence, "\x1b]52;c;"), "\a")
	bytes, err := base64.StdEncoding.DecodeString(body)
	if err != nil || string(bytes) != "safe\ntext" {
		t.Fatalf("clipboard text contains terminal controls: %q %v", bytes, err)
	}
}
