package model

import "strings"

const NativePolicySummary = "observed policy constraint violation"

// PolicyScope recognizes the policy suffix after a complete incident target.
// A check, path or node may itself be named "policy".
func PolicyScope(scope, summary string) bool {
	base, suffix := strings.CutSuffix(scope, "/policy")
	if !suffix {
		return false
	}
	_, target, ok := strings.Cut(base, "/")
	if !ok {
		return false
	}
	switch target {
	case "path", "asset", "external", "check":
		// Older collectors also used this spelling for a policy violation
		// on an unqualified check whose ID was a scope component.
		return summary == NativePolicySummary
	default:
		return true
	}
}
