package tui

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestEditorFormTranslationCoverage(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	numericHints := map[string]bool{"": true, "1…300": true, "1…86400": true, "5…86400": true, "ID": true}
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
			if !ok {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			receiver, ok := method.X.(*ast.Ident)
			if !ok {
				return true
			}
			var texts []ast.Expr
			if receiver.Name == "f" && method.Sel.Name == "add" && len(call.Args) >= 4 {
				texts = []ast.Expr{call.Args[0], call.Args[3]}
			}
			if strings.HasPrefix(filename, "editor") && receiver.Name == "errors" && method.Sel.Name == "New" && len(call.Args) == 1 {
				texts = call.Args
			}
			for _, expr := range texts {
				literal, ok := expr.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				text, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatal(err)
				}
				if numericHints[text] {
					continue
				}
				for _, lang := range []string{"zh", "ja"} {
					m := &Model{Language: lang, nativeTerminal: true}
					if m.editorError(text) == text {
						t.Errorf("%s: missing %s editor text: %q", filename, lang, text)
					}
				}
			}
			return true
		})
	}
}

func TestEditorValidationTemplateCoverageAndIdentity(t *testing.T) {
	files, err := filepath.Glob("../config/*.go")
	if err != nil {
		t.Fatal(err)
	}
	// Decode/JSONC/include errors are file loading diagnostics, not draft validation.
	skip := map[string]bool{"jsonc.go": true, "includes.go": true, "file_commit_js.go": true}
	for _, filename := range files {
		if strings.HasSuffix(filename, "_test.go") || skip[filepath.Base(filename)] {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filename, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			receiver, ok := method.X.(*ast.Ident)
			if !ok {
				return true
			}
			if !(receiver.Name == "errors" && method.Sel.Name == "New" || receiver.Name == "fmt" && method.Sel.Name == "Errorf") {
				return true
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			template, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := editorValidationWords[template]; !ok {
				t.Errorf("%s: missing validation translation %q", filename, template)
			}
			return true
		})
	}
	for template, pair := range editorValidationWords {
		verbs := validationVerb.FindAllString(template, -1)
		message := validationVerb.ReplaceAllStringFunc(template, func(verb string) string {
			switch verb {
			case "%q":
				return `"original_ID"`
			case "%d":
				return "7"
			case "%w":
				return "invalid project ID"
			default:
				return "original_ID"
			}
		})
		for i, lang := range []string{"zh", "ja"} {
			if fmt.Sprint(validationVerb.FindAllString(pair[i], -1)) != fmt.Sprint(verbs) {
				t.Errorf("%s changed placeholders: %s", lang, template)
				continue
			}
			m := &Model{Language: lang, nativeTerminal: true}
			translated := m.editorError(message)
			if translated == message {
				t.Errorf("%s untranslated: %s", lang, template)
			}
			if strings.Contains(message, "original_ID") && !strings.Contains(translated, "original_ID") {
				t.Errorf("%s lost ID: %s", lang, template)
			}
			m.nativeTerminal = false
			if m.editorError(message) != message {
				t.Errorf("browser changed: %s", template)
			}
		}
	}
	m := &Model{Language: "zh", nativeTerminal: true}
	if got := m.editorError(`check check_ID: invalid project ID`); got != `检查 check_ID：项目 ID 无效` {
		t.Fatal(got)
	}
	if got := m.editorError(`ID "original_ID" is already used`); !strings.Contains(got, `"original_ID"`) {
		t.Fatal(got)
	}
	if got := m.editorError(`unknown vendor response: do not translate me`); got != `unknown vendor response: do not translate me` {
		t.Fatal(got)
	}
}
