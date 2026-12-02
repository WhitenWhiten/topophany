package app

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestCLIHelpFollowsLanguageWithoutRenamingOptions(t *testing.T) {
	t.Setenv("TOPO_LANG", "zh")
	var out, stderr bytes.Buffer
	a := &App{Out: &out, Err: &stderr}
	if err := a.Run(t.Context(), []string{"--help"}); err != nil || !strings.Contains(out.String(), "快速开始") {
		t.Fatalf("root help language: %v", err)
	}
	if err := a.Run(t.Context(), []string{"login", "--help"}); !errors.Is(err, flag.ErrHelp) ||
		!strings.Contains(stderr.String(), "采集器的 HTTPS URL") || !strings.Contains(stderr.String(), "-server") {
		t.Fatalf("login help language: %v", err)
	}
	stderr.Reset()
	if err := a.Run(t.Context(), []string{"history", "--lang", "ja", "--help"}); !errors.Is(err, flag.ErrHelp) ||
		!strings.Contains(stderr.String(), "読み取るサンプル数") || !strings.Contains(stderr.String(), "-limit") {
		t.Fatalf("history help language: %v", err)
	}
}

func TestSubcommandSyntaxAndLocalOptionsLocalized(t *testing.T) {
	for _, lang := range []string{"zh", "ja"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv("TOPO_LANG", lang)
			for _, command := range []string{"local", "sources", "alerts", "profiles", "views", "preferences", "auth"} {
				var out, stderr bytes.Buffer
				a := &App{Out: &out, Err: &stderr}
				if err := a.Run(t.Context(), []string{command, "--help"}); err != nil {
					t.Fatal(err)
				}
				if strings.Contains(out.String(), "Usage:") || !strings.Contains(out.String(), "topo "+command) {
					t.Fatalf("%s: %s", command, out.String())
				}
			}
			var out, stderr bytes.Buffer
			a := &App{Out: &out, Err: &stderr}
			err := a.Run(t.Context(), []string{"local", "add", "--help"})
			if !errors.Is(err, flag.ErrHelp) || !strings.Contains(stderr.String(), "-kind") || strings.Contains(stderr.String(), "probe type:") {
				t.Fatalf("%v: %s", err, stderr.String())
			}
		})
	}
}

func TestRootHelpTranslatesCommandDescriptionsAndRetainsSyntax(t *testing.T) {
	for _, lang := range []string{"zh", "ja"} {
		got := localizedRootHelp(lang)
		for _, syntax := range []string{"topo local add --kind KIND TARGET", "topo sync --from DIR --to DIR", "--json-errors", "history_unsupported_in_direct_mode"} {
			if !strings.Contains(got, syntax) {
				t.Errorf("%s lost %q", lang, syntax)
			}
		}
		for _, english := range []string{"save a local check", "Credentials and preferences live", "print the version"} {
			if strings.Contains(got, english) {
				t.Errorf("%s untranslated %q", lang, english)
			}
		}
	}
	if localizedRootHelp("en") != help {
		t.Fatal("English help changed")
	}
}

func TestSetupAndReleaseHelpLanguage(t *testing.T) {
	for _, lang := range []string{"zh", "ja"} {
		t.Run(lang, func(t *testing.T) {
			t.Setenv("TOPO_LANG", lang)
			var out, stderr bytes.Buffer
			a := &App{In: strings.NewReader(""), Out: &out, Err: &stderr}
			_ = a.Run(t.Context(), []string{"setup", "--task", "direct"})
			if strings.Contains(stderr.String(), "Profile name") || stderr.Len() == 0 {
				t.Fatal(stderr.String())
			}
			for _, prompt := range []string{"Authentication (%s)", "Allow unencrypted HTTP for this source (y/N)", "Trusted CA PEM path (blank for system trust)"} {
				if cliText(prompt) == prompt {
					t.Fatal("untranslated prompt", prompt)
				}
			}
			out.Reset()
			if err := a.Run(t.Context(), []string{"management", "release", "--help"}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "mirror-receipt") || strings.Contains(out.String(), "Usage:") {
				t.Fatal(out.String())
			}
		})
	}
}
