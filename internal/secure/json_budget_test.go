package secure

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestJSONBudgetCountsDecodedStringsAndScopedKeys(t *testing.T) {
	key := strings.Repeat(`\u0061`, 128)
	value := strings.Repeat(`\u0061`, 4096)
	for _, raw := range []string{
		`{"` + key + `":"` + value + `"}`,
		`[{"x":1},{"x":{"x":2}},[],{"x":3}]`,
		`{"\"":[",{}]","\\","\""],"\\":"\ud83d\ude80"}`,
		`"` + strings.Repeat("🙂", 1024) + `"`,
	} {
		if err := JSONBudget([]byte(raw)); err != nil {
			t.Errorf("valid JSON refused (length %d): %v", len(raw), err)
		}
	}
	for _, raw := range []string{
		`{"` + key + `a":0}`, `"` + value + `a"`,
		`{"a":{"a":1},"\u0061":2}`, `{"":null,"":false}`,
		`{"🙂":1,"\ud83d\ude42":2}`, `{"\\":0,"\u005c":1}`,
		"{\"\xff\":1,\"�\":2}", `"` + strings.Repeat("\xff", 1366) + `"`,
	} {
		if JSONBudget([]byte(raw)) == nil {
			t.Errorf("overlong string or duplicate key accepted (length %d)", len(raw))
		}
	}
}

func TestJSONBudgetContainerBoundaries(t *testing.T) {
	for _, tc := range []struct {
		raw                          string
		members, entries, containers int
		accept                       bool
	}{
		{" [ { \"a\" : [ ] }, { \"a\" : 2 } ] ", 1, 2, 4, true},
		{`[{"a":[]},{"a":2}]`, 1, 2, 3, false},
		{`[{"a":[]},{"a":2}]`, 1, 1, 4, false},
		{`{"a":{},"b":[]}`, 1, 2, 4, false},
		{`{"a":[]}`, 1, 0, 2, true},
		{`[{}]`, 0, 1, 2, true},
		{strings.Repeat("[", 32) + "0" + strings.Repeat("]", 32), 1, 1, 33, true},
		{strings.Repeat("[", 33) + strings.Repeat("]", 33), 1, 1, 33, true},
		{strings.Repeat("[", 33) + "0" + strings.Repeat("]", 33), 1, 1, 33, false},
	} {
		err := JSONResponseBudget([]byte(tc.raw), tc.members, tc.entries, tc.containers)
		if (err == nil) != tc.accept {
			t.Errorf("unexpected result for %+v: %v", tc, err)
		}
	}
}

func TestJSONBudgetRequiresValidSyntax(t *testing.T) {
	for _, raw := range []string{"", `true false`, `{"a":1,}`, `[1 2]`, `[01]`, `{"a":"\`, `"\x23"`, `{"x":42]`, `}`} {
		if JSONBudget([]byte(raw)) == nil {
			t.Fatalf("accepted invalid JSON %q", raw)
		}
	}
	for _, raw := range []string{`{"a":1,"b":?}`, `{"a":0,"\q":1}`} {
		var want, got *json.SyntaxError
		if !errors.As(json.Unmarshal([]byte(raw), &struct{}{}), &want) ||
			!errors.As(JSONBudget([]byte(raw)), &got) || got.Offset != want.Offset {
			t.Errorf("syntax error lost its original byte offset for %q", raw)
		}
	}
}
