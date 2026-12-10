package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// Every function that starts a successor with spawnAndWatch stands this
// daemon's bookings down first, and re-arms them for a successor that
// did not start. Both armed while the successor starts, a booking due in
// those seconds ran in each daemon. The startup update did this; the two
// live handoffs, windowHandoff and handoffTo, did not. (Found by review.)
//
// The headless startup handoff starts its successor with spawnSuccessor
// after the daemon's cleanup, which disarms, so it is not a site here.
func TestEverySuccessorStartStandsBookingsDownFirst(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	calls := func(n ast.Node, name string) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return false
		}
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			return fn.Name == name
		case *ast.SelectorExpr:
			return fn.Sel.Name == name
		}
		return false
	}
	fset := token.NewFileSet()
	sites := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name.Name == "spawnAndWatch" {
				continue
			}
			var disarm, spawn, rearm token.Pos
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch {
				case calls(n, "spawnAndWatch") && spawn == token.NoPos:
					spawn = n.Pos()
				case calls(n, "Disarm") && disarm == token.NoPos:
					disarm = n.Pos()
				case calls(n, "Rearm") && rearm == token.NoPos:
					rearm = n.Pos()
				}
				return true
			})
			if spawn == token.NoPos {
				continue
			}
			sites[fn.Name.Name] = true
			if disarm == token.NoPos || disarm > spawn {
				t.Errorf("%s starts a successor at %s with this daemon's bookings armed", fn.Name.Name, fset.Position(spawn))
			}
			if rearm == token.NoPos || rearm < spawn {
				t.Errorf("%s does not re-arm the bookings when its successor does not start", fn.Name.Name)
			}
		}
	}
	for _, want := range []string{"runGUI", "windowHandoff", "handoffTo"} {
		if !sites[want] {
			t.Errorf("%s no longer starts a successor with spawnAndWatch, so this test no longer checks it (sites: %v)", want, sites)
		}
	}
}
