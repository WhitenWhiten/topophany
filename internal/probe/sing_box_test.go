package probe

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestSingBoxReadsOnlyClashModeAndSelectedGroup(t *testing.T) {
	t.Setenv("TOPO_SING_TEST_KEY", "synthetic-engine-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer synthetic-engine-token" {
			t.Error("unexpected controller request")
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/configs":
			_, _ = io.WriteString(w, `{"mode":"Rule","mode-list":["Rule","Direct"],"tun":null}`)
		case "/proxies":
			_, _ = io.WriteString(w, `{"proxies":{"primary":{"type":"Selector","now":"private-peer","all":["private-peer"]}}}`)
		default:
			t.Error("unexpected route", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c := testkit.Config()
	x := c.Checks[0]
	x.Kind, x.Target = "sing-box", server.URL
	x.Adapter = model.AdapterOptions{TokenEnv: "TOPO_SING_TEST_KEY", ExpectedMode: "direct", RootProxy: "primary"}
	c.Checks[0] = x
	if err := config.Validate(c); err != nil {
		t.Fatal(err)
	}
	got := (Runner{}).Run(context.Background(), c, x)
	if got.Evidence != "reported" || got.Connectivity || got.Outcome != "policy" || got.Code != "sing_box_mode_mismatch" ||
		got.Facts["sing_box_mode"] != "rule" || got.Facts["group_selected"] != "true" {
		t.Fatalf("unexpected engine evidence: %+v", got)
	}
	for _, value := range got.Facts {
		if strings.Contains(value, "private-peer") || strings.Contains(value, "synthetic-engine-token") {
			t.Fatal("controller returned private data in its facts")
		}
	}
}
