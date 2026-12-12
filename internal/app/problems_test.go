package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/direct"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/view"
)

func TestProblemTextKeepsEvidenceOnOneSafeLine(t *testing.T) {
	const summary = "故障\r\nsite\tstatus\x1b\u009b\u202e"
	v := view.View{Snapshot: model.Snapshot{Incidents: []model.Incident{{ID: "issue", Scope: "home/check/web", Summary: summary}}}}
	var out bytes.Buffer
	a := App{Out: &out}
	if err := a.problems(v, header{}, "incident:issue", false); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(out.String(), "\r\t\x1b\u009b\u202e") || strings.Count(out.String(), "故障 site status") != 2 {
		t.Fatalf("unsafe or missing incident text: %q", out.String())
	}
	out.Reset()
	var result struct{ Problems []view.Problem }
	if err := a.problems(v, header{}, "incident:issue", true); err != nil || json.Unmarshal(out.Bytes(), &result) != nil ||
		len(result.Problems) != 1 || result.Problems[0].Target != summary {
		t.Fatal("JSON must retain the original evidence")
	}
}

func TestDirectProblemsStopsBeforeOpeningSource(t *testing.T) {
	root, _, _, hits := directCommandFixture(t)
	for _, tc := range []struct{ language, hint string }{
		{"en", "incidents"}, {"zh", "事件"}, {"ja", "インシデント"},
	} {
		out, _, err := invoke("", "problems", "--source", "direct", "--profile", "desktop", "--direct-root", root, "--lang", tc.language)
		if out != "" || direct.AsError(err).Code != "problems_unsupported_in_direct_mode" ||
			!strings.Contains(err.Error(), tc.hint) || !strings.Contains(err.Error(), "topo status --source direct --profile") {
			t.Errorf("missing guidance for %s: %v", tc.language, err)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("unsupported command started %d reads", hits.Load())
	}
	var result struct{ Error errorDiagnostic }
	_, diag, err := invoke("", "--json-errors", "problems", "node:test", "--source", "direct", "--profile", "absent", "--direct-root", root)
	if exitCode(err) != 1 || json.Unmarshal([]byte(diag), &result) != nil ||
		result.Error.Code != "problems_unsupported_in_direct_mode" || !strings.Contains(result.Error.Next, "topo status") {
		t.Fatal("missing structured guidance", diag)
	}
}

func TestProblemCommandsReadSyntheticEvidence(t *testing.T) {
	out, _, err := invoke("", "preview", "--scenario", "1", "problems", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var result struct{ Problems []view.Problem }
	if json.Unmarshal([]byte(out), &result) != nil || len(result.Problems) == 0 {
		t.Fatal(out)
	}
	for _, p := range result.Problems {
		out, _, err = invoke("", "preview", "--scenario", "1", "problems", p.ID)
		if err != nil || out == "" {
			t.Fatal(out, err)
		}
	}
	if _, _, err = invoke("", "preview", "problems", "missing"); err == nil {
		t.Fatal("missing group accepted")
	}
}
