package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
)

// The SSH terminals and browser tabs of the last run come back in every
// mode that serves, and only once it serves: StartRestore takes the files
// a restart left, and a daemon built and thrown away for a startup update
// must not. Read from the syntax, as TestEveryStartupModeTriesToUpdate
// reads its call, because what breaks is a call that is not there.
func TestEveryServingModeRestores(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "modes.go", nil, 0)
	if err != nil {
		t.Fatalf("parse modes.go: %v", err)
	}
	want := map[string]int{"runDaemon": 0, "runGUI": 0, "runEmbedded": 0, "runSuccessor": 0}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if _, watched := want[fn.Name.Name]; !watched {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "StartRestore" {
					want[fn.Name.Name]++
				}
			}
			return true
		})
	}
	var wrong []string
	for name, n := range want {
		if n != 1 {
			wrong = append(wrong, name)
		}
	}
	sort.Strings(wrong)
	if len(wrong) > 0 {
		t.Errorf("these modes do not call StartRestore exactly once: %s", strings.Join(wrong, ", "))
	}
}

// A clean stop writes the terminals and tabs down, released, before it
// closes them: closed first, there is nothing left to write.
func TestTheCleanupReleasesBeforeClosing(t *testing.T) {
	src, err := os.ReadFile("wire.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	release := strings.Index(s, "d.ReleaseRestore()")
	// No line ends in what is looked for: a checkout on Windows has CRLF.
	for _, closing := range []string{"browserManager.Close()", `sshManager.CloseAll("localcode stopped", true)`} {
		at := strings.Index(s, closing)
		if release < 0 || at < 0 || release > at {
			t.Errorf("ReleaseRestore at %d, %q at %d: the release must come first", release, closing, at)
		}
	}
}
