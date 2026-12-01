package rollup

import (
	"reflect"
	"testing"
	"time"
)

func TestBackfillIdempotentAndCapacityPreservesDestination(t *testing.T) {
	now := t0.Add(72 * time.Hour)
	source, target := New(MaxLimit), New(MaxLimit)
	feed(source, "source", t0, t0.Add(time.Hour), time.Minute, time.Minute, always("ok"), now)
	feed(target, "local", t0, t0.Add(time.Hour), time.Minute, time.Minute, always("fail"), now)
	source.Settle(now)
	target.Settle(now)
	before := target.Clone()
	target.limit = target.size
	if n, _, err := target.Backfill(source, time.Time{}, now.Add(-24*time.Hour), now, false); err == nil || n != 0 {
		t.Fatalf("capacity accepted: %d %v", n, err)
	}
	if !reflect.DeepEqual(before.series, target.series) {
		t.Fatal("capacity refusal changed existing evidence")
	}
	target.limit = MaxLimit
	n, _, err := target.Backfill(source, time.Time{}, now.Add(-24*time.Hour), now, false)
	if err != nil || n == 0 {
		t.Fatalf("first import: %d %v", n, err)
	}
	if n, conflicts, err := target.Backfill(source, time.Time{}, now.Add(-24*time.Hour), now, false); err != nil || n != 0 || conflicts != 0 {
		t.Fatalf("repeat import: %d %d %v", n, conflicts, err)
	}
}

func TestBackfillConflictRequiresExplicitReplacement(t *testing.T) {
	now := t0.Add(72 * time.Hour)
	source, target := New(MaxLimit), New(MaxLimit)
	feed(source, "check", t0, t0.Add(time.Hour), time.Minute, time.Minute, always("ok"), now)
	feed(target, "check", t0, t0.Add(time.Hour), time.Minute, time.Minute, always("fail"), now)
	source.Settle(now)
	target.Settle(now)
	before := target.Clone()
	if n, conflicts, err := target.Backfill(source, time.Time{}, now.Add(-24*time.Hour), now, false); err != nil || n != 0 || conflicts == 0 {
		t.Fatalf("conflict: %d %d %v", n, conflicts, err)
	}
	if !reflect.DeepEqual(before.series, target.series) {
		t.Fatal("conflict overwrote local evidence")
	}
	if n, conflicts, err := target.Backfill(source, time.Time{}, now.Add(-24*time.Hour), now, true); err != nil || n == 0 || conflicts == 0 {
		t.Fatalf("replace: %d %d %v", n, conflicts, err)
	}
	if n, conflicts, err := target.Backfill(source, time.Time{}, now.Add(-24*time.Hour), now, true); err != nil || n != 0 || conflicts != 0 {
		t.Fatalf("repeat replace: %d %d %v", n, conflicts, err)
	}
}
