package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestTrailActionsHaveWords: the Audit page has words for every action this code can write in the trail (web/src/lib/
// labels.ts), and for no others. It reads the code itself: what's given as an Audit's Action, followed through any
// parameter that carries it. An action it can't work out fails, rather than being missed.
func TestTrailActionsHaveWords(t *testing.T) {
	written := trailActions(t, "../..")
	words := auditWords(t, "../../web/src/lib/labels.ts")
	for _, action := range slices.Sorted(maps.Keys(written)) {
		if !words[action] {
			t.Errorf("%s: the action %q has no words in labels.ts", written[action], action)
		}
	}
	for _, action := range slices.Sorted(maps.Keys(words)) {
		if written[action] == "" {
			t.Errorf("labels.ts has words for %q, which nothing writes", action)
		}
	}
}

func auditWords(t *testing.T, path string) map[string]bool {
	t.Helper()
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	words := map[string]bool{}
	for _, table := range []string{"AUDIT_ACTIONS", "AUDIT_REFUSED", "ACCOUNT_ACTIONS"} {
		_, rest, found := strings.Cut(string(source), "const "+table+": Record<string, string> = {\n")
		body, _, ended := strings.Cut(rest, "\n}")
		if !found || !ended {
			t.Fatalf("labels.ts has no %s", table)
		}
		for _, entry := range regexp.MustCompile(`(?m)^\s+"?([a-z-]+)"?: "`).FindAllStringSubmatch(body, -1) {
			words[entry[1]] = true
		}
	}
	return words
}

// trailActions is every action the module's code gives a store.Audit, with where.
func trailActions(t *testing.T, root string) map[string]string {
	t.Helper()
	fset, packages := token.NewFileSet(), map[string][]*ast.File{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		packages[filepath.Dir(path)] = append(packages[filepath.Dir(path)], file)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	found, exported := map[string]string{}, map[string]int{}
	readers := []*trailPackage{}
	for _, files := range packages {
		p := &trailPackage{t: t, fset: fset, files: files, found: found, unclear: map[string]bool{}, constants: map[string]string{},
			carries: map[string]int{}, exported: exported}
		for _, file := range files {
			p.readConstants(file)
		}
		readers = append(readers, p)
	}
	// A parameter that carries an action makes its function's callers ones to read, and theirs, until no more turn up.
	for known := -1; ; {
		now := len(exported)
		for _, p := range readers {
			for _, file := range p.files {
				p.read(file)
			}
			now += len(p.carries)
		}
		if now == known {
			return found
		}
		known = now
	}
}

type trailPackage struct {
	t         *testing.T
	fset      *token.FileSet
	files     []*ast.File
	found     map[string]string
	unclear   map[string]bool
	constants map[string]string
	// Which argument of a function is an action, by the function's name: this package's, and any package's exported ones.
	carries, exported map[string]int
}

func (p *trailPackage) readConstants(file *ast.File) {
	for _, decl := range file.Decls {
		if group, ok := decl.(*ast.GenDecl); ok && group.Tok == token.CONST {
			for _, spec := range group.Specs {
				value := spec.(*ast.ValueSpec)
				for i, name := range value.Names {
					if i < len(value.Values) {
						if literal, ok := value.Values[i].(*ast.BasicLit); ok && literal.Kind == token.STRING {
							p.constants[name.Name], _ = strconv.Unquote(literal.Value)
						}
					}
				}
			}
		}
	}
}

func (p *trailPackage) read(file *ast.File) {
	for _, decl := range file.Decls {
		// A function, or a package's variable holding calls, such as a table of routes.
		in, _ := decl.(*ast.FuncDecl)
		ast.Inspect(decl, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.CompositeLit:
				if list, ok := node.Type.(*ast.ArrayType); ok && named(list.Elt) == "Audit" {
					for _, element := range node.Elts {
						if entry, ok := element.(*ast.CompositeLit); ok && entry.Type == nil {
							p.entry(in, entry)
						}
					}
				} else if named(node.Type) == "Audit" {
					p.entry(in, node)
				}
			case *ast.AssignStmt:
				for i, left := range node.Lhs {
					if field, ok := left.(*ast.SelectorExpr); !ok || field.Sel.Name != "Action" {
						continue
					} else if len(node.Rhs) == len(node.Lhs) {
						p.action(in, node.Rhs[i])
					} else {
						p.cannotTell(left)
					}
				}
			case *ast.CallExpr:
				at, ok := p.carries[named(node.Fun)]
				if !ok {
					at, ok = p.exported[named(node.Fun)]
				}
				if ok && at < len(node.Args) {
					p.action(in, node.Args[at])
				}
			}
			return true
		})
	}
}

func (p *trailPackage) entry(in *ast.FuncDecl, entry *ast.CompositeLit) {
	for _, element := range entry.Elts {
		if field, ok := element.(*ast.KeyValueExpr); !ok {
			p.cannotTell(element)
		} else if named(field.Key) == "Action" {
			p.action(in, field.Value)
		}
	}
}

func (p *trailPackage) cannotTell(node ast.Node) {
	if where := p.fset.Position(node.Pos()).String(); !p.unclear[where] {
		p.unclear[where] = true
		p.t.Errorf("%s: can't tell which action this is", where)
	}
}

// action notes what an expression given as an action can be.
func (p *trailPackage) action(in *ast.FuncDecl, value ast.Expr) {
	where := p.fset.Position(value.Pos()).String()
	switch value := value.(type) {
	case *ast.BasicLit:
		action, _ := strconv.Unquote(value.Value)
		p.found[action] = where
		return
	case *ast.Ident:
		if action, ok := p.constants[value.Name]; ok {
			p.found[action] = where
			return
		}
		if in == nil {
			break
		}
		at, known := 0, false
		for _, field := range in.Type.Params.List {
			for _, name := range field.Names {
				if name.Name == value.Name {
					known = true
					if p.carries[in.Name.Name] = at; in.Name.IsExported() {
						p.exported[in.Name.Name] = at
					}
				}
				at++
			}
		}
		ast.Inspect(in, func(node ast.Node) bool {
			if set, ok := node.(*ast.AssignStmt); ok && len(set.Lhs) == len(set.Rhs) {
				for i, left := range set.Lhs {
					if named(left) == value.Name {
						known = true
						p.action(in, set.Rhs[i])
					}
				}
			}
			return true
		})
		if known {
			return
		}
	}
	p.cannotTell(value)
}

// named is a name's last part: startJob of s.startJob, Audit of store.Audit.
func named(node ast.Node) string {
	switch node := node.(type) {
	case *ast.Ident:
		return node.Name
	case *ast.SelectorExpr:
		return node.Sel.Name
	}
	return ""
}
