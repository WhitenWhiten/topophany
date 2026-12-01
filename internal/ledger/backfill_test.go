package ledger

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestBackfillCapacityAndLocalEpisodes(t *testing.T) {
	now := time.Now().UTC()
	record := func(id string) model.IncidentRecord {
		return model.IncidentRecord{ID: id, Scope: "home", State: "closed", Opened: now.Add(-time.Hour), Since: now.Add(-time.Hour), Closed: now.Add(-time.Minute), Ended: Recovered}
	}
	records := make([]model.IncidentRecord, MaxRecords)
	for i := range records {
		records[i] = record(fmt.Sprint(i))
	}
	l := With(records)
	if n, err := l.Backfill([]model.IncidentRecord{record("new")}, time.Time{}, now); n != 0 || err == nil {
		t.Fatalf("capacity accepted: %d %v", n, err)
	}
	if !reflect.DeepEqual(records, l.Records()) {
		t.Fatal("capacity evicted destination episodes")
	}
	if n, err := l.Backfill(records[:1], time.Time{}, now); n != 0 || err != nil {
		t.Fatalf("duplicate: %d %v", n, err)
	}
}

func TestBackfillWriteFailureAndActiveEpisodePreserved(t *testing.T) {
	now := time.Now().UTC()
	active := model.IncidentRecord{ID: "check", Scope: "home", State: "open", Opened: now.Add(-time.Hour), Since: now.Add(-time.Hour)}
	l := With([]model.IncidentRecord{active})
	closed := active
	closed.State = "closed"
	closed.Closed = now.Add(-time.Minute)
	closed.Ended = Recovered
	if n, err := l.Backfill([]model.IncidentRecord{closed}, time.Time{}, now); n != 0 || err != nil {
		t.Fatalf("overlap: %d %v", n, err)
	}
	closed.ID = "other"
	l.path = "unused"
	l.writeFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
	if n, err := l.Backfill([]model.IncidentRecord{closed}, time.Time{}, now); n != 0 || err == nil {
		t.Fatalf("failed write: %d %v", n, err)
	}
	if !reflect.DeepEqual(l.Records(), []model.IncidentRecord{active}) {
		t.Fatal("failed import changed local incident")
	}
}
