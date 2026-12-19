package outbox

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkPendingBatchRead(b *testing.B) {
	q, err := Open(b.TempDir(), "lab", 2<<20)
	if err != nil {
		b.Fatal(err)
	}
	defer q.Close()
	v := makeBatch(1)
	prototype := v.Observations[0]
	prototype.Detail = strings.Repeat("reading ", 80)
	v.Observations = nil
	for i := range 100 {
		o := prototype
		o.Sequence = uint64(i + 1)
		o.ID = fmt.Sprintf("home.boot.%d", i+1)
		v.Observations = append(v.Observations, o)
	}
	id := Recipient("collector")
	if err := q.Add(v, []string{id}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		items, err := q.ReadPending(id, 100, 1<<20)
		if err != nil || len(items) != 1 {
			b.Fatal(err)
		}
	}
}
