package app

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"runtime"
	"strings"
	"testing"
)

func TestWindowsServiceRejectsUnsupervisedCommands(t *testing.T) {
	var output bytes.Buffer
	a := &App{Out: io.Discard, Err: &output}
	if err := a.Run(t.Context(), []string{"windows-service", "--help"}); !errors.Is(err, flag.ErrHelp) ||
		!strings.Contains(output.String(), "-name") {
		t.Fatalf("service help was unavailable: %v", err)
	}
	for _, args := range [][]string{
		{"windows-service", "--name", "service", "--", "install"},
		{"windows-service", "--name", "a b", "--", "worker"},
	} {
		if err := a.Run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Fatalf("invalid SCM command reached the dispatcher: %v", err)
		}
	}
	if runtime.GOOS != "windows" {
		err := a.Run(t.Context(), []string{"windows-service", "--name", "topo", "--", "worker", "--data", "test"})
		if err == nil || !strings.Contains(err.Error(), "only on Windows") {
			t.Fatalf("valid role did not reach the platform dispatch boundary: %v", err)
		}
	}
}
