package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// The window's startup update stands this daemon's bookings down before
// it starts the new version, and puts them back if the new one does not
// start. Both armed while the new one started, a booking due in those
// seconds ran in each. (Found by review.)
//
// A source check, since driving runGUI needs a window, which a test must
// not open. TestRearmPutsTheBookingsBackAfterANewVersionDidNotStart in
// internal/agent covers what Rearm does.
func TestTheWindowsStartupUpdateStandsItsBookingsDownFirst(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "modes.go", nil, 0)
	if err != nil {
		t.Fatalf("parse modes.go: %v", err)
	}
	var gui *ast.FuncDecl
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "runGUI" {
			gui = fn
		}
	}
	if gui == nil {
		t.Fatal("runGUI not found in modes.go; the check is not looking at anything")
	}
	called := func(n ast.Node, name string) bool {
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
	var disarm, spawn token.Pos
	var failed *ast.IfStmt
	ast.Inspect(gui.Body, func(n ast.Node) bool {
		if called(n, "Disarm") && disarm == token.NoPos {
			disarm = n.Pos()
		}
		if called(n, "spawnAndWatch") && spawn == token.NoPos {
			spawn = n.Pos()
		}
		if is, ok := n.(*ast.IfStmt); ok && is.Init != nil && failed == nil {
			ast.Inspect(is.Init, func(m ast.Node) bool {
				if called(m, "spawnAndWatch") {
					failed = is
				}
				return true
			})
		}
		return true
	})
	if spawn == token.NoPos || failed == nil {
		t.Fatal("runGUI no longer starts the new version through spawnAndWatch; the check is not looking at anything")
	}
	if disarm == token.NoPos || disarm > spawn {
		t.Errorf("runGUI starts the new version at %s without first disarming its own bookings (Disarm at %v)",
			fset.Position(spawn), fset.Position(disarm))
	}
	rearmed := false
	ast.Inspect(failed.Body, func(n ast.Node) bool {
		if called(n, "Rearm") {
			rearmed = true
		}
		return true
	})
	if !rearmed {
		t.Errorf("when the new version does not start, runGUI goes on serving this daemon without re-arming its bookings (%s)",
			fset.Position(failed.Pos()))
	}
}
