package outbox

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestWorkerNegotiatesBatchCompressionPerUpload(t *testing.T) {
	cfg := testkit.Config()
	batch := makeBatch(1)
	for i := 2; i <= 100; i++ {
		batch.Observations = append(batch.Observations, makeBatch(uint64(i)).Observations[0])
	}
	raw, err := json.Marshal(batch)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		advertise bool
		count     int
		reject    int
	}{
		{"legacy", false, 100, 0}, {"enabled", true, 100, 0}, {"small", true, 1, 0},
		{"bad-request", true, 100, 400}, {"size", true, 100, 413}, {"unsupported", true, 100, 415},
		{"throttled", true, 100, 429}, {"unauthorized", true, 100, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend, st := collector(t, cfg, nil)
			type upload struct {
				encoding string
				size     int64
			}
			posts := make(chan upload, 4)
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					if !tc.advertise {
						json.NewEncoder(w).Encode(map[string]string{"project": cfg.Project, "observer": "home", "instance": "old", "collector_id": st.CollectorID()})
						return
					}
				} else {
					first := calls.Add(1) == 1
					posts <- upload{r.Header.Get("Content-Encoding"), r.ContentLength}
					if first && tc.reject != 0 {
						w.Header().Set("Retry-After", "10")
						w.WriteHeader(tc.reject)
						return
					}
				}
				backend.Config.Handler.ServeHTTP(w, r)
			}))
			defer server.Close()
			d, err := NewDelivery(client.Profile{Project: cfg.Project, Servers: []client.Endpoint{{URL: server.URL, CollectorID: st.CollectorID(), Token: workerToken}}}, batch.Revision)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			d.VerifyObserver = "home"
			now := time.Now()
			d.Now = func() time.Time { return now }
			q := queue(t)
			part := batch
			part.Observations = batch.Observations[:tc.count]
			if err := q.Add(part, d.Recipients()); err != nil {
				t.Fatal(err)
			}
			result := d.Tick(t.Context(), q, nil)[0]
			if len(posts) != 1 {
				t.Fatal("unexpected upload count", len(posts), result)
			}
			first := <-posts
			if (first.encoding == "gzip") != (tc.advertise && tc.count == 100) {
				t.Fatal("wrong encoding", first)
			}
			if first.encoding == "gzip" && first.size >= int64(len(raw)) {
				t.Fatal("no compression saving", first)
			}
			if tc.name == "enabled" {
				t.Logf("100 samples: plain=%d gzip=%d", len(raw), first.size)
			}
			if tc.reject != 0 {
				if n, _ := q.Stats(); n != 1 || result.Accepted != 0 || result.Quarantined != 0 || result.Diagnostic.HTTPStatus != tc.reject {
					t.Fatal("lost pending data", result, n)
				}
				d.Tick(t.Context(), q, nil)
				if len(posts) != 0 {
					t.Fatal("ignored retry-after")
				}
				now = now.Add(11 * time.Second)
				result = d.Tick(t.Context(), q, nil)[0]
				if len(posts) != 1 {
					t.Fatal("no recovery", result)
				}
				again := <-posts
				if (again.encoding == "gzip") != (tc.reject == 429 || tc.reject == 401) {
					t.Fatal("wrong retry encoding", again)
				}
			}
			if result.Accepted != tc.count || result.Error != "" {
				t.Fatal(result)
			}
			rows, _ := st.View()
			if len(rows) != tc.count {
				t.Fatal("wrong stored count", len(rows))
			}
			for i, row := range rows {
				if row.ID != fmt.Sprintf("home.boot.%d", i+1) || !row.SampledAt.Equal(batch.Observations[i].SampledAt) {
					t.Fatal("sample changed", row.ID)
				}
			}
		})
	}
}
