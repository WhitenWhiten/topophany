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
