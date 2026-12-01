package rollup

import (
	"errors"
	"reflect"
	"sort"
	"time"
)

// Backfill copies complete historical buckets from an independent replica.
// Both snapshots settle to the same age tiers. Counts from overlapping buckets
// cannot be added because the underlying sample identities are gone.
func (r *Store) Backfill(source *Store, since, before, now time.Time, preferSource bool) (copied, conflicts int, err error) {
	src := source.Clone()
	src.limit = int64(^uint64(0) >> 1)
	for _, series := range src.series {
		if open := series.open; open != nil && open.at+open.stale <= before.UnixMilli() {
			src.spend(series, open.at, open.at+open.stale, open.class, now.UnixMilli())
		}
	}
	src.Settle(now)
	r.Settle(now)
	r.mu.Lock()
	defer r.mu.Unlock()
	// Stage every bucket change; capacity refusal must not evict local evidence.
	original, originalSize := r.series, r.size
	r.series = make(map[string]*series, len(original))
	for key, value := range original {
		cloned := *value
		cloned.buckets = append([]bucket(nil), value.buckets...)
		r.series[key] = &cloned
	}
	// Finalize expired live tails in the staged destination before comparing
	// sealed buckets. Otherwise its last historical bucket is excluded forever.
	for _, value := range r.series {
		if tail := value.open; tail != nil && tail.at+tail.stale <= before.UnixMilli() {
			r.spend(value, tail.at, tail.at+tail.stale, tail.class, now.UnixMilli())
			value.open = nil
		}
	}
	for key, other := range src.series {
		if r.current != nil && !r.current(key) {
			continue
		}
		dest := r.series[key]
		if dest == nil {
			dest = &series{owner: other.owner}
		}
		if dest.owner != other.owner {
			conflicts += len(other.buckets)
			continue
		}
		start := sort.Search(len(other.buckets), func(i int) bool { return since.IsZero() || other.buckets[i].start >= since.UnixMilli() })
		pending := dest.buckets
		var merged []bucket
		added := 0
		for _, b := range other.buckets[start:] {
			if b.end() > before.UnixMilli() {
				break
			}
			for len(pending) > 0 && pending[0].end() <= b.start {
				merged = append(merged, pending[0])
				pending = pending[1:]
			}
			// The newest destination sample's separately accounted live interval
			// takes precedence while it overlaps this bucket.
			if dest.open != nil && dest.open.at < b.end() && dest.open.at+dest.open.stale > b.start {
				conflicts++
				continue
			}
			if len(pending) > 0 && pending[0].start < b.end() {
				old := pending[0]
				if reflect.DeepEqual(b, old) {
					continue
				}
				conflicts++
				if !preferSource || old.start != b.start || old.width != b.width {
					continue
				}
				pending = pending[1:]
			}
			merged = append(merged, b)
			added++
		}
		if added > 0 {
			dest.buckets = append(merged, pending...)
			first := max(other.first, dest.buckets[0].start)
			if dest.first == 0 || first < dest.first {
				dest.first = first
			}
			dest.updated = max(dest.updated, other.updated)
			r.series[key] = dest
			copied += added
		}
	}
	if copied == 0 {
		r.series, r.size = original, originalSize
		return 0, conflicts, nil
	}
	r.size = diskBytes
	for key, value := range r.series {
		value.size = seriesSize(key, value.owner) + int64(len(value.recent))*boundaryBytes
		for _, b := range value.buckets {
			value.size += b.size()
		}
		r.size += value.size
	}
	if r.size > r.limit {
		r.series, r.size = original, originalSize
		return 0, conflicts, errors.New("backfilled rollups exceed destination budget; destination preserved")
	}
	return copied, conflicts, nil
}
