package uptimekuma

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/adapters/sourceutil"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/source"
)

const Name = "uptime-kuma"

type Adapter struct{}

func (Adapter) Validate(s model.Source) error {
	if err := sourceutil.ValidateSource(s, sourceutil.SourcePolicy{Adapter: Name, BaseName: "status page", CredentialOptional: true, AllowAPISuffix: true}); err != nil {
		return err
	}
	u, _ := url.Parse(s.Target)
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[len(parts)-2] != "status" || parts[len(parts)-1] == "" || s.CredentialEnv != "" {
		return errors.New("uptime-kuma requires a published /status/SLUG URL with anonymous access")
	}
	return nil
}

func read(ctx context.Context, io source.IO, s model.Source, heartbeat bool, result any) error {
	if err := (Adapter{}).Validate(s); err != nil {
		return err
	}
	if code := sourceutil.ReadBudget(s, io.Pages(), 1); code != "" {
		return failed(code)
	}
	u, _ := url.Parse(s.Target)
	// Replace the last /status/ component for installations mounted below a prefix.
	index := strings.LastIndex(strings.TrimSuffix(u.Path, "/"), "/status/")
	base, slug := u.Path[:index], strings.TrimSuffix(u.Path[index+len("/status/"):], "/")
	u.Path = base + "/api/status-page/"
	if heartbeat {
		u.Path += "heartbeat/"
	}
	u.Path += slug
	response, err := sourceutil.Get(ctx, io, s, u.String(), map[string]string{"Accept": "application/json"})
	if err != nil {
		return err
	}
	if response.Status != 200 || !sourceutil.JSONContentType(response.ContentType) {
		return failed("kuma_response")
	}
	if sourceutil.JSONBudget(response.Body, model.MaxSourceObjects, model.MaxSourceObjects, 65536) != nil || json.Unmarshal(response.Body, result) != nil {
		return failed("kuma_json")
	}
	return nil
}
func failed(code string) error {
	return source.NewError(code, "Uptime Kuma status page could not be read")
}

func ValidObjectID(id string) bool {
	n, e := strconv.ParseUint(id, 10, 63)
	return e == nil && n > 0 && strconv.FormatUint(n, 10) == id
}

func Discover(ctx context.Context, io source.IO, s model.Source) ([]source.DiscoveredObject, error) {
	var page struct {
		Config struct {
			Published *bool `json:"published"`
		} `json:"config"`
		Groups *[]struct {
			Monitors []struct {
				ID   int64
				Name string
			} `json:"monitorList"`
		} `json:"publicGroupList"`
	}
	if err := read(ctx, io, s, false, &page); err != nil {
		return nil, err
	}
	if page.Config.Published == nil || !*page.Config.Published {
		return nil, failed("kuma_page_not_published")
	}
	if page.Groups == nil {
		return nil, failed("kuma_json")
	}
	seen := map[int64]bool{}
	objects := []source.DiscoveredObject{}
	for _, group := range *page.Groups {
		for _, monitor := range group.Monitors {
			if monitor.ID < 1 {
				return nil, failed("kuma_monitor_id")
			}
			if seen[monitor.ID] {
				continue
			}
			if len(seen) >= s.MaxObjects {
				return nil, failed("kuma_discovery_budget")
			}
			id := strconv.FormatInt(monitor.ID, 10)
			name := strings.TrimSpace(secure.Text(monitor.Name))
			if name == "" || len(name) > 128 {
				name = "Monitor " + id
			}
			objects = append(objects, source.DiscoveredObject{ID: id, Name: name})
			seen[monitor.ID] = true
		}
	}
	return objects, nil
}

type beat struct {
	Status *int
	Time   string
	Ping   *int64
}

func (Adapter) Collect(ctx context.Context, io source.IO, s model.Source, requests []source.Request) ([]source.Reading, error) {
	if code := sourceutil.ObjectBudget(s, len(requests)); code != "" {
		return nil, failed(code)
	}
	wanted := map[string]bool{}
	for _, req := range requests {
		if !ValidObjectID(req.Object) || wanted[req.Object] || len(req.Reports) != 1 || req.Reports[0] != model.ReportTypeStatus {
			return nil, failed("invalid_object_request")
		}
		wanted[req.Object] = true
	}
	// The public heartbeat endpoint alone does not attest that the page is
	// still published. Recheck public membership before each collection.
	if code := sourceutil.ReadBudget(s, io.Pages(), 2); code != "" {
		return nil, failed(code)
	}
	objects, err := Discover(ctx, io, s)
	if err != nil {
		return nil, err
	}
	public := map[string]bool{}
	for _, object := range objects {
		if wanted[object.ID] {
			public[object.ID] = true
		}
	}
	if len(public) == 0 {
		return nil, nil
	}
	var page struct {
		Beats map[string][]beat `json:"heartbeatList"`
	}
	if err := read(ctx, io, s, true, &page); err != nil {
		return nil, err
	}
	if len(page.Beats) > s.MaxObjects {
		return nil, failed("object_budget")
	}
	if page.Beats == nil {
		return nil, failed("kuma_json")
	}
	readings := make([]source.Reading, 0, len(requests))
	for _, req := range requests {
		if !public[req.Object] {
			continue
		}
		beats := page.Beats[req.Object]
		if len(beats) == 0 {
			continue
		}
		if len(beats) > 100 {
			return nil, failed("kuma_heartbeat_budget")
		}
		last := beats[len(beats)-1]
		at, err := time.Parse("2006-01-02 15:04:05", last.Time)
		if err != nil {
			at, err = time.Parse(time.RFC3339Nano, last.Time)
		}
		if err != nil || at.IsZero() || last.Status == nil {
			return nil, failed("kuma_heartbeat")
		}
		health := "unknown"
		switch *last.Status {
		case 0:
			health = "down"
		case 1:
			health = "up"
		case 2, 3:
		default:
			return nil, failed("kuma_status")
		}
		result := model.ExternalReport{ReportMeta: model.ReportMeta{Schema: model.ReportSchema, Object: req.Object, ObservedAt: at.UTC(), TimeBasis: model.TimeBasisUpstreamSample}, Status: &model.StatusReport{Status: health, UpstreamLatencyMS: last.Ping}}
		readings = append(readings, source.Reading{Object: req.Object, Report: result})
	}
	return readings, nil
}
