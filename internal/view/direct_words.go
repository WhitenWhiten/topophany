package view

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed direct.en.json
var directWordsJSON []byte
var directWords map[string]string
var directWordsOnce sync.Once

func DirectText(key string) string {
	directWordsOnce.Do(func() { _ = json.Unmarshal(directWordsJSON, &directWords) })
	return directWords[key]
}

// DirectConnection names the actual sources, including mixed-vendor profiles.
func DirectConnection(status SourcesStatus) string {
	adapter, mixed, reported := "", false, false
	for _, src := range status.Sources {
		mixed = mixed || adapter != "" && adapter != src.Adapter
		reported = reported || src.Adapter == "uptime-kuma"
		adapter = src.Adapter
	}
	if mixed {
		if reported {
			return DirectText("connection_sources")
		}
		return DirectText("connection_mixed")
	}
	switch adapter {
	case "beszel":
		return DirectText("connection")
	case "nezha":
		return DirectText("connection_nezha")
	case "uptime-kuma":
		return DirectText("connection_uptime_kuma")
	case "komari":
		return DirectText("connection_komari")
	case "cf-server-monitor":
		return DirectText("connection_cf_server_monitor")
	default:
		return DirectText("connection_mixed")
	}
}

// DirectWord keeps resource-only presentation stable while status bindings use
// the broader reported-data vocabulary. Neither wording asserts reachability.
func (v View) DirectWord(key string) string {
	for _, check := range v.Snapshot.Topology.Checks {
		if check.External != nil && check.External.Report == "status" {
			if word := DirectText(key + "_reported"); word != "" {
				return word
			}
		}
	}
	return DirectText(key)
}

func (v View) DirectConnection() string {
	status, _ := v.SourcesStatus()
	return DirectConnection(status)
}
func (v View) directVerdict() Verdict {
	status, _ := v.SourcesStatus()
	glyph := "○"
	if status.State == "ready" {
		glyph = "●"
	} else if status.State == "partial" {
		glyph = "▲"
	}
	text := v.DirectWord(status.State)
	if status.Reason == "samples_stale" {
		text = v.DirectWord(status.Reason)
	}
	return Verdict{State: status.State, Glyph: glyph, Text: text}
}
