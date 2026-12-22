package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var verbs = regexp.MustCompile(`%[a-z]`)

func TestDutchKeepsTheFormatVerbs(t *testing.T) {
	for en, nl := range dutch {
		if !slices.Equal(verbs.FindAllString(en, -1), verbs.FindAllString(nl, -1)) {
			t.Errorf("verbs differ:\n%q\n%q", en, nl)
		}
	}
}

// Every literal passed to i18n.T, Text, Errorf or translatedError in the
// sources must have a Dutch translation.
func TestDutchIsComplete(t *testing.T) {
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "frontend" {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			name := ""
			switch f := call.Fun.(type) {
			case *ast.SelectorExpr:
				if x, ok := f.X.(*ast.Ident); ok && x.Name == "i18n" {
					name = f.Sel.Name
				}
			case *ast.Ident:
				if f.Name == "translatedError" {
					name = f.Name
				}
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if name == "" || name == "SetLanguage" || !ok {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := dutch[s]; !ok {
				t.Errorf("%s: no Dutch translation for %q", path, s)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFallsBackToEnglish(t *testing.T) {
	defer SetLanguage("en")
	SetLanguage("nl")
	if got := T("%d keys", 2); got != "2 sleutels" {
		t.Errorf("got %q", got)
	}
	if got := Text("not translated"); got != "not translated" {
		t.Errorf("got %q", got)
	}
	SetLanguage("xx")
	if got := T("%d keys", 2); got != "2 keys" {
		t.Errorf("got %q", got)
	}
}
