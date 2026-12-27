package store

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Whoever adds a problem has to give it a code: add asks for one. This holds the code to the list in
// problem.go, and that list to the one in docs/format.md, where programs look it up.
func TestEveryProblemHasADocumentedCode(t *testing.T) { // INV-26
	set := token.NewFileSet()
	var files []*ast.File
	paths, _ := filepath.Glob("*.go")
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(set, p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}}
	c := types.Config{Error: func(error) {}} // other packages are not looked up, and do not matter here
	pkg, _ := c.Check("store", set, files, &info)
	isCode := func(x types.Type) bool { return x != nil && strings.HasSuffix(x.String(), "store.Code") }
	var codes []string
	for _, o := range info.Defs {
		if v, ok := o.(*types.Const); ok && isCode(v.Type()) && v.Parent() == pkg.Scope() {
			s, _ := strconv.Unquote(v.Val().ExactString())
			codes = append(codes, s)
			if !regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`).MatchString(s) {
				t.Errorf("%q is no code", s)
			}
		}
	}
	used := 0
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if isCode(info.Types[n].Type) && filepath.Base(set.Position(n.Pos()).Filename) != "problem.go" {
					t.Errorf("%s: %s is written out here; add it to the list in problem.go", set.Position(n.Pos()), n.Value)
				}
			case *ast.CallExpr:
				if isCode(info.Types[n.Fun].Type) {
					t.Errorf("%s: a code is made from something else here", set.Position(n.Pos()))
				}
				if s, ok := n.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "add" && len(n.Args) > 1 && isCode(info.Types[n.Args[0]].Type) {
					used++
				}
			case *ast.CompositeLit:
				if x := info.Types[n].Type; x != nil && strings.HasSuffix(x.String(), "store.Problem") && filepath.Base(set.Position(n.Pos()).Filename) != "problem.go" {
					t.Errorf("%s: a problem is made without add", set.Position(n.Pos()))
				}
			}
			return true
		})
	}
	if len(codes) < 20 || used < 20 {
		t.Fatalf("the search finds only %d codes and %d uses", len(codes), used)
	}
	b, err := os.ReadFile("../../docs/format.md")
	if err != nil {
		t.Fatal(err)
	}
	_, doc, _ := strings.Cut(string(b), "| code |")
	doc, _, _ = strings.Cut(doc, "\n\n")
	var listed []string
	for _, m := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\|").FindAllStringSubmatch(doc, -1) {
		listed = append(listed, m[1])
	}
	slices.Sort(codes)
	slices.Sort(listed)
	if !slices.Equal(codes, listed) {
		t.Fatalf("in the code: %v\nin docs/format.md: %v", codes, listed)
	}
}
