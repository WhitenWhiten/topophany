package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Flag descriptions are user-facing text. This catches newly added options
// without coupling translation to machine names, defaults or error payloads.
func TestFlagDescriptionTranslationCoverage(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]bool{"String": true, "StringVar": true, "Bool": true, "BoolVar": true, "Int": true, "IntVar": true, "Int64": true, "Int64Var": true, "Uint": true, "UintVar": true, "Uint64": true, "Uint64Var": true, "Duration": true, "DurationVar": true}
	for _, filename := range files {
		if strings.HasSuffix(filename, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filename, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 3 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !methods[sel.Sel.Name] {
				return true
			}
			receiver, ok := sel.X.(*ast.Ident)
			if !ok || receiver.Name != "f" {
				return true
			}
			literal, ok := call.Args[len(call.Args)-1].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			description, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			if description == "" {
				return true
			}
			pair, ok := helpWords[description]
			if !ok || pair[0] == "" || pair[1] == "" {
				t.Errorf("%s: missing flag description translation: %q", filename, description)
			}
			return true
		})
	}
}
