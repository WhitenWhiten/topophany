package tui

import (
	"strings"
	"testing"
	"time"
)

func TestChineseDemoUsesLocalizedControlsAndVerdict(t *testing.T) {
	d, err := NewDemo("zh", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	d.m.Width, d.m.Height = 140, 40
	snap, err := d.sim.Snapshot(d.m.Observer, d.m.Now)
	if err != nil {
		t.Fatal(err)
	}
	d.m.Snapshot = snap
	rendered := strings.Join(d.m.Render(), "\n")
	for _, text := range []string{"概览", "筛选", "服务可用性"} {
		if !strings.Contains(rendered, text) {
			t.Fatal("missing localized UI", text)
		}
	}
	if strings.Contains(rendered, "ALL CLEAR") {
		t.Fatal("unscoped English verdict in Chinese demo")
	}
}

func TestNativeFormLanguagePreservesFieldIdentityAndBrowserGate(t *testing.T) {
	for _, lang := range []string{"zh", "ja"} {
		m := &Model{Language: lang, nativeTerminal: true}
		for _, label := range []string{"Availability scope", "DNS expected records", "Host disk paths", "Mihomo root proxy", "New check", "Credential environment"} {
			if m.terminalText(label) == label {
				t.Errorf("%s missing %q", lang, label)
			}
		}
		f := &Form{}
		f.add("Availability scope", "remote", fText, "")
		if f.val("Availability scope") != "remote" {
			t.Fatal("translated storage identity")
		}
		raw := "vendor supplied failure: policy violation"
		if m.terminalText(raw) != raw {
			t.Fatal("external text changed")
		}
		m.nativeTerminal = false
		if m.terminalText("Availability scope") != "Availability scope" {
			t.Fatal("browser presentation changed")
		}
	}
}
