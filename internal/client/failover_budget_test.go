package client

import (
	"context"
	"encoding/json"
	"github.com/WhitenWhiten/topophany/internal/engine"
	"github.com/WhitenWhiten/topophany/internal/testkit"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMonitorDeadlineReservesBackupAttempt(t *testing.T) {
	c := testkit.Config()
	var backupCalls atomic.Int32
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		backupCalls.Add(1)
		_ = json.NewEncoder(w).Encode(engine.Build(c, "audit", "", nil, nil, time.Now()))
	}))
	defer second.Close()
	cl, e := New(Profile{Project: c.Project, Servers: []Endpoint{{URL: first.URL, Token: strings.Repeat("a", 64)}, {URL: second.URL, Token: strings.Repeat("a", 64)}}})
	if e != nil {
		t.Fatal(e)
	}
	defer cl.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, _, e = cl.SourcedViews(ctx, "")
	if e != nil {
		t.Fatalf("monitor budget consumed by primary: backup calls=%d error=%v", backupCalls.Load(), e)
	}
}

func TestHistoryAndRollupsShareDeadlineAcrossReplicas(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer slow.Close()
	id := strings.Repeat("a", 64)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/history":
			_ = json.NewEncoder(w).Encode(History{Project: "lab", Revision: id, Check: "check", Contract: id})
		case "/v1/rollups":
			_ = json.NewEncoder(w).Encode(Rollups{Project: "lab", Revision: id, Check: "check", Contract: id, Step: 3600})
		default:
			t.Error("unexpected read", r.URL.Path)
		}
	}))
	defer good.Close()
	c := newClient(t, slow.URL, good.URL)
	for _, kind := range []string{"history", "rollups"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			var served string
			var err error
			if kind == "history" {
				_, served, err = c.History(ctx, "check", 1)
			} else {
				_, served, err = c.Rollups(ctx, "check", "1h", "1d")
			}
			if err != nil || served != good.URL {
				t.Fatal("slow response consumed the backup's deadline", served, err)
			}
		})
	}
}
