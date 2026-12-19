package runner

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestDispatchWaitsForRunnableWork(t *testing.T) {
	now := time.Now()
	due := []time.Time{now, now.Add(time.Minute), now.Add(-time.Second), now.Add(-time.Second)}
	active := []bool{false, false, true, true}
	checks := make([]model.Check, len(due))
	checks[0].MaintenanceUntil = now.Add(time.Hour)
	ready, wake := readyWork(now, due, active, checks, make([]int, 0, len(due)))
	if len(ready) != 0 || !wake.Equal(due[1]) {
		t.Fatal(ready, wake)
	}
	source := now.Add(30 * time.Second)
	if !nextDispatch(wake, source).Equal(source) || !nextDispatch(wake, time.Time{}).Equal(wake) {
		t.Fatal("wrong pool armed")
	}
	active[1] = true
	ready, wake = readyWork(now, due, active, checks, ready)
	if len(ready) != 0 || !wake.Equal(checks[0].MaintenanceUntil) {
		t.Fatal("maintenance deadline", ready, wake)
	}
	active[2], active[3] = false, false
	ready, wake = readyWork(now.Add(time.Hour), due, active, checks, ready)
	if !slices.Equal(ready, []int{2, 3, 0}) || !wake.IsZero() {
		t.Fatal("overdue order or polling during execution", ready, wake)
	}
}

func TestSchedulerLongSleepAndRouteCompletion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := testkit.Config()
		first := c.Checks[0]
		second := first
		second.ID = "other"
		c.Checks = []model.Check{first, second}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		var starts []time.Time
		s, err := New(c, "home", 2, func(_ context.Context, _ model.Config, x model.Check) model.Observation {
			at := time.Now()
			time.Sleep(10 * time.Millisecond)
			return model.Observation{Check: x.ID, SampledAt: at}
		}, func(v model.Observation) error {
			starts = append(starts, v.SampledAt)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		due := start.Add(time.Hour)
		s.next = map[string]time.Time{first.ID: due, second.ID: due}
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx) }()
		time.Sleep(time.Hour + time.Second)
		synctest.Wait()
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if len(starts) != 2 || !starts[0].Equal(due) || !starts[1].Equal(due.Add(10*time.Millisecond)) {
			t.Fatal("route stalled or overlapped", starts)
		}
	})
}

func TestSchedulerNoLocalWorkWaitsForCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := testkit.Config()
		for i := range cfg.Checks {
			if cfg.Checks[i].Observer == "home" {
				cfg.Checks[i].Disabled = true
			}
		}
		s, err := New(cfg, "home", 32, func(context.Context, model.Config, model.Check) model.Observation {
			t.Error("disabled check ran")
			return model.Observation{}
		}, func(model.Observation) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx) }()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("idle scheduler stopped before reload or cancellation")
		default:
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}
