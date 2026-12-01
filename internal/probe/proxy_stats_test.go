package probe

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/adapters/grpcwire"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestProxyStatsReadsExactCounterWithoutReset(t *testing.T) {
	const counter = "outbound>>>private-route>>>traffic>>>uplink"
	const total = 9007199254740993
	for _, tt := range []struct{ kind, service string }{{"xray", "xray"}, {"v2ray", "v2ray.core"}} {
		t.Run(tt.kind, func(t *testing.T) {
			s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
				want := grpcwire.StringField(1, counter)
				if r.Method != "POST" || r.ProtoMajor != 2 || r.URL.Path != "/"+tt.service+".app.stats.command.StatsService/GetStats" ||
					len(raw) != 5+len(want) || !bytes.Equal(raw[5:], want) {
					t.Error("expected a bounded GetStats request with no reset argument")
					w.WriteHeader(400)
					return
				}
				stat := append(grpcwire.StringField(1, counter), 0x10)
				stat = binary.AppendUvarint(stat, total)
				reply := grpcwire.StringField(1, string(stat))
				header := make([]byte, 5)
				binary.BigEndian.PutUint32(header[1:], uint32(len(reply)))
				w.Header().Set("Content-Type", "application/grpc")
				w.Header().Set("Trailer", "Grpc-Status")
				_, _ = w.Write(append(header, reply...))
				w.Header().Set("Grpc-Status", "0")
			}))
			s.Config.Protocols = &http.Protocols{}
			s.Config.Protocols.SetUnencryptedHTTP2(true)
			s.Start()
			defer s.Close()
			c := testkit.Config()
			x := c.Checks[0]
			x.Kind, x.Target, x.Path = tt.kind, strings.TrimPrefix(s.URL, "http://"), ""
			x.Adapter = model.AdapterOptions{ProxyStats: &model.ProxyStatsOptions{Counter: counter}}
			c.Checks[0] = x
			if err := config.Validate(c); err != nil {
				t.Fatal(err)
			}
			got := (Runner{}).Run(context.Background(), c, x)
			if got.Evidence != "reported" || got.Connectivity || got.Outcome != "ok" || got.Facts["traffic_bytes"] != "9007199254740993" {
				t.Fatalf("did not preserve the reported counter: %+v", got)
			}
			if strings.Contains(config.Public(c).Checks[0].Adapter.ProxyStats.Counter, "private-route") {
				t.Fatal("public topology exposed the configured counter tag")
			}
		})
	}
}
