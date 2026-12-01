package probe

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/adapters/grpcwire"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestGRPCHealthUsesNamedServiceAndVerifiedServingStatus(t *testing.T) {
	var serving atomic.Uint32
	serving.Store(1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1024))
		want := grpcwire.StringField(1, "api")
		if r.ProtoMajor != 2 || r.Method != "POST" || r.URL.Path != "/grpc.health.v1.Health/Check" ||
			len(raw) != 5+len(want) || !bytes.Equal(raw[5:], want) {
			t.Error("invalid Health.Check request")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/grpc")
		w.Header().Set("Trailer", "Grpc-Status")
		_, _ = w.Write([]byte{0, 0, 0, 0, 2, 8, byte(serving.Load())})
		w.Header().Set("Grpc-Status", "0")
	}))
	server.Config.Protocols = &http.Protocols{}
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	defer server.Close()
	x := model.Check{ID: "rpc", Kind: "grpc-health", GRPCService: "api", Target: server.URL, TimeoutSeconds: 2}
	r := Runner{}
	if o := r.Run(t.Context(), model.Config{}, x); o.Outcome != "ok" || o.Evidence != "measured" || o.Facts["grpc_health"] != "serving" {
		t.Fatalf("bad serving result %+v", o)
	}
	serving.Store(2)
	if o := r.Run(t.Context(), model.Config{}, x); o.Outcome != "fail" || o.Code != "grpc_not_serving" || !o.Connectivity {
		t.Fatalf("bad not-serving result %+v", o)
	}
}
