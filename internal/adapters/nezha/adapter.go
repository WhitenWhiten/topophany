// Package nezha reads resource samples from the Nezha Dashboard inventory API.
package nezha

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/adapters/sourceutil"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/source"
)

type Adapter struct{}

func (Adapter) Validate(s model.Source) error {
	return sourceutil.ValidateSource(s, sourceutil.SourcePolicy{Adapter: "nezha", BaseName: "Dashboard"})
}

func (a Adapter) Collect(ctx context.Context, io source.IO, s model.Source, requests []source.Request) ([]source.Reading, error) {
	if a.Validate(s) != nil {
		return nil, failure("nezha_config")
	}
	if code := sourceutil.ObjectBudget(s, len(requests)); code != "" {
		return nil, failure(code)
	}
	wanted := make(map[uint64]bool, len(requests))
	for _, request := range requests {
		id, err := strconv.ParseUint(request.Object, 10, 64)
		if err != nil || id == 0 || strconv.FormatUint(id, 10) != request.Object || wanted[id] {
			return nil, failure("invalid_object_request")
		}
		if len(request.Reports) != 1 || request.Reports[0] != model.ReportTypeResource {
			return nil, failure("unsupported_report_type")
		}
		wanted[id] = true
	}
	records, token, err := inventory(ctx, io, s, s.MaxObjects)
	if err != nil {
		return nil, err
	}
	readings, err := decodeInventory(records, wanted)
	if err != nil {
		return nil, err
	}
	for i := range readings {
		if err := sourceutil.GuardReport(&readings[i].Report, token); err != nil {
			if errors.Is(err, sourceutil.ErrCredentialReflection) {
				return nil, failure("nezha_credential_reflection")
			}
			return nil, failure("nezha_report")
		}
	}
	if ctx.Err() != nil {
		return nil, failure("source_canceled")
	}
	return readings, nil
}

func failure(code string) error {
	return source.NewError(code, "Nezha Dashboard data could not be collected")
}

// Maps preserve case-sensitive wire names. JSONBudget rejects duplicate keys
// and limits ignored fields before the selected resources are decoded.
type object map[string]json.RawMessage

func inventory(ctx context.Context, io source.IO, s model.Source, maxObjects int) ([]object, string, error) {
	if err := (Adapter{}).Validate(s); err != nil {
		return nil, "", err
	}
	if code := sourceutil.ReadBudget(s, io.Pages(), 1); code != "" {
		return nil, "", failure(code)
	}
	if ctx.Err() != nil {
		return nil, "", failure("source_canceled")
	}
	token, err := io.Credential(ctx, s)
	if err != nil {
		return nil, "", failure(sourceutil.IOFailureCode(ctx, err))
	}
	if !sourceutil.ValidCredential(token, 12, 1024-len("Bearer ")) {
		return nil, "", failure("nezha_credential")
	}
	url := strings.TrimRight(s.Target, "/") + "/api/v1/server"
	resp, err := sourceutil.Get(ctx, io, s, url, map[string]string{
		"Accept": "application/json", "Authorization": "Bearer " + token,
	})
	if err != nil {
		return nil, "", failure(source.Code(err))
	}
	switch resp.Status {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, "", failure("nezha_auth")
	case http.StatusTooManyRequests:
		return nil, "", failure("nezha_rate_limited")
	default:
		return nil, "", failure("nezha_http")
	}
	if !sourceutil.JSONContentType(resp.ContentType) {
		return nil, "", failure("nezha_content_type")
	}
	body := resp.Body
	if sourceutil.JSONBudget(body, 128, model.MaxSourceObjects, 32768) != nil {
		return nil, "", failure("nezha_json")
	}
	var envelope object
	if json.Unmarshal(body, &envelope) != nil || envelope == nil {
		return nil, "", failure("nezha_json")
	}
	var success bool
	if json.Unmarshal(envelope["success"], &success) != nil || !success {
		return nil, "", failure("nezha_response")
	}
	// Nezha omits the data field for an empty authorized inventory.
	var records []object
	if raw, ok := envelope["data"]; ok && json.Unmarshal(raw, &records) != nil {
		return nil, "", failure("nezha_json")
	}
	if len(records) > maxObjects {
		return nil, "", failure("object_budget")
	}
	return records, token, nil
}

func ValidObjectID(id string) bool {
	n, e := strconv.ParseUint(id, 10, 64)
	return e == nil && n != 0 && strconv.FormatUint(n, 10) == id
}

func Discover(ctx context.Context, io source.IO, s model.Source) ([]source.DiscoveredObject, error) {
	records, token, err := inventory(ctx, io, s, 1000)
	if err != nil {
		return nil, err
	}
	seen := map[uint64]bool{}
	result := make([]source.DiscoveredObject, 0, len(records))
	for _, r := range records {
		var id uint64
		if json.Unmarshal(r["id"], &id) != nil || id == 0 || seen[id] {
			return nil, failure("nezha_record_identity")
		}
		seen[id] = true
		key := strconv.FormatUint(id, 10)
		if strings.Contains(key, token) {
			return nil, failure("nezha_credential_reflection")
		}
		var name string
		_ = json.Unmarshal(r["name"], &name)
		name = strings.TrimSpace(secure.Text(name))
		if name == "" || len(name) > 128 || strings.Contains(name, token) {
			name = "Server " + key
		}
		result = append(result, source.DiscoveredObject{ID: key, Name: name})
	}
	return result, nil
}
func decodeInventory(records []object, wanted map[uint64]bool) ([]source.Reading, error) {
	readings := make([]source.Reading, 0, len(wanted))
	seen := make(map[uint64]bool, len(records))
	for _, record := range records {
		var id uint64
		if json.Unmarshal(record["id"], &id) != nil || id == 0 || seen[id] {
			return nil, failure("nezha_record_identity")
		}
		seen[id] = true
		if !wanted[id] {
			continue
		}
		report, err := resource(record, strconv.FormatUint(id, 10))
		if err != nil {
			return nil, err
		}
		if report != nil {
			readings = append(readings, source.Reading{Object: report.Object, Report: *report})
		}
	}
	return readings, nil
}

func resource(record object, id string) (*model.ExternalReport, error) {
	var at time.Time
	if raw, ok := record["last_active"]; ok && json.Unmarshal(raw, &at) != nil {
		return nil, failure("nezha_sample_time")
	}
	at = at.UTC()
	var state, host object
	if raw, ok := record["state"]; ok && json.Unmarshal(raw, &state) != nil {
		return nil, failure("nezha_json")
	}
	if at.IsZero() || state == nil {
		return nil, nil
	}
	if raw, ok := record["host"]; ok && json.Unmarshal(raw, &host) != nil {
		return nil, failure("nezha_json")
	}
	fields := make(map[string]string)
	cpu, status := sourceutil.ResourceNumber(state["cpu"])
	if cpu != nil && *cpu > 100 {
		cpu, status = nil, model.FieldInvalid
	}
	if status != model.FieldKnown {
		fields["cpu.percent"] = status
	}
	memory := &model.MemoryReport{Basis: "nezha_bytes"}
	memory.TotalBytes, memory.UsedBytes, memory.Percent = capacity(fields, "memory.", host["mem_total"], state["mem_used"])
	disk := model.DiskReport{ID: "aggregate", Basis: "nezha_aggregate_bytes"}
	disk.TotalBytes, disk.UsedBytes, disk.Percent = capacity(fields, "disk.aggregate.", host["disk_total"], state["disk_used"])
	sample := sha256.Sum256([]byte(id + "\n" + at.Format(time.RFC3339Nano)))
	return &model.ExternalReport{
		ReportMeta: model.ReportMeta{
			Schema: model.ReportSchema, Object: id, SampleID: fmt.Sprintf("nezha-%x", sample),
			ObservedAt: at, TimeBasis: model.TimeBasisUpstreamSample, Fields: fields,
		},
		Resource: &model.ResourceReport{
			CPU: &model.CPUReport{Percent: cpu, Basis: "nezha_agent_percent"}, Memory: memory, Disks: []model.DiskReport{disk},
			ResourceMetrics: resourceMetrics(fields, host, state),
		},
	}, nil
}

func resourceMetrics(fields map[string]string, host, state object) model.ResourceMetrics {
	bytes := func(raw json.RawMessage, field string) *uint64 {
		value, availability := byteCount(raw)
		if availability != model.FieldKnown {
			fields[field] = availability
		}
		return value
	}
	rate := func(key, field string) *float64 {
		if value := bytes(state[key], field); value != nil {
			return new(float64(*value))
		}
		return nil
	}
	load := func(key, field string) *float64 {
		value, availability := sourceutil.ResourceNumber(state[key])
		if availability != model.FieldKnown {
			fields[field] = availability
		}
		return value
	}
	swap := model.SwapReport{
		TotalBytes: bytes(host["swap_total"], "swap.total_bytes"),
		UsedBytes:  bytes(state["swap_used"], "swap.used_bytes"),
	}
	if swap.TotalBytes != nil && swap.UsedBytes != nil && *swap.UsedBytes > *swap.TotalBytes {
		swap.UsedBytes = nil
		fields["swap.used_bytes"] = model.FieldInvalid
	}
	return model.ResourceMetrics{
		Network: model.NetworkReport{
			RXBytesPerSecond: rate("net_in_speed", "network.rx_bytes_per_second"),
			TXBytesPerSecond: rate("net_out_speed", "network.tx_bytes_per_second"),
		},
		Swap: swap,
		Load: model.LoadReport{
			Avg1m:  load("load_1", "load.avg_1m"),
			Avg5m:  load("load_5", "load.avg_5m"),
			Avg15m: load("load_15", "load.avg_15m"),
		},
	}
}

func capacity(fields map[string]string, prefix string, rawTotal, rawUsed json.RawMessage) (*uint64, *uint64, *float64) {
	total, totalState := byteCount(rawTotal)
	used, usedState := byteCount(rawUsed)
	if total != nil && *total == 0 {
		total, totalState = nil, model.FieldInvalid
	}
	if total != nil && used != nil && *used > *total {
		used, usedState = nil, model.FieldInvalid
	}
	if totalState != model.FieldKnown {
		fields[prefix+"total_bytes"] = totalState
	}
	if usedState != model.FieldKnown {
		fields[prefix+"used_bytes"] = usedState
	}
	if totalState == model.FieldInvalid || usedState == model.FieldInvalid {
		fields[prefix+"percent"] = model.FieldInvalid
		return total, used, nil
	}
	if total == nil || used == nil {
		fields[prefix+"percent"] = model.FieldMissing
		return total, used, nil
	}
	return total, used, new(float64(*used) / float64(*total) * 100)
}

func byteCount(raw json.RawMessage) (*uint64, string) {
	var value *uint64
	if len(raw) > 0 && json.Unmarshal(raw, &value) != nil {
		return nil, model.FieldInvalid
	}
	if value == nil {
		return nil, model.FieldMissing
	}
	return value, model.FieldKnown
}
