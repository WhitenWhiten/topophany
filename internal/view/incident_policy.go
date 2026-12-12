package view

import (
	"slices"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
)

// A policy incident has no failed request and so no other observer to
// contrast it with and no hypothesis the engine could draw: what it has is
// what its samples observed. The view says that, in the sample's own words
// and with the values the declaration was compared with.

// incidentHypothesis is the line the incident's details show under its
// hypothesis or policy heading: the engine's hypothesis, else, when every
// check in the incident is a policy sample, what those samples say was
// violated, a line each (see policyFinding). Empty when there is nothing to
// say, so no heading stands over nothing.
func (rb *rowBuilder) incidentHypothesis(i model.Incident) string {
	if i.Hypothesis != "" || len(i.Checks) == 0 {
		return i.Hypothesis
	}
	if rb.policySamples == nil {
		rb.policySamples = make(map[string]*model.Observation)
		for _, c := range rb.view.Snapshot.Checks {
			if c.Last != nil && c.Last.Outcome == "policy" {
				rb.policySamples[c.ID] = c.Last
			}
		}
	}
	lines := []string{}
	for _, id := range i.Checks {
		last := rb.policySamples[id]
		if last == nil {
			return ""
		}
		line := last.Detail
		if found := policyFinding(rb.checkDef(id), last); found != "" {
			line += " (" + found + ")"
		}
		if line != "" && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// policyFinding is what a policy sample reported against what its check
// declares, for the policies that compare a reported word or colo with a
// declared one: "answered from LAX; declared HKG, NRT", "WARP off; declared
// on". A value the sample did not keep (a colo withheld from a secret
// request) is left out and the declaration is still said. Empty for any
// other policy, whose detail already says it all.
func policyFinding(x model.Check, o *model.Observation) string {
	say := func(reported, declared string) string {
		parts := []string{}
		if reported != "" {
			parts = append(parts, reported)
		}
		if declared != "" {
			parts = append(parts, "declared "+declared)
		}
		return strings.Join(parts, "; ")
	}
	trace := model.TraceExpectations{}
	if x.HTTP.ExpectedTrace != nil {
		trace = *x.HTTP.ExpectedTrace
	}
	word := func(label, got string) string {
		if got == "" {
			return ""
		}
		return label + " " + got
	}
	colo := func(got string) string {
		if got == "" {
			return ""
		}
		return "answered from " + got
	}
	switch o.Code {
	case "pop_mismatch":
		return say(colo(o.Facts["edge_pop"]), strings.Join(x.HTTP.ExpectedPops, ", "))
	case "colo_mismatch":
		return say(colo(o.Facts["trace_colo"]), strings.Join(trace.Colos, ", "))
	case "warp_mismatch":
		return say(word("WARP", o.Facts["trace_warp"]), trace.Warp)
	case "gateway_mismatch":
		return say(word("Gateway", o.Facts["trace_gateway"]), trace.Gateway)
	}
	return ""
}
