package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileCreatesFileAndDirs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "out.txt")

	input, _ := json.Marshal(map[string]string{"path": path, "content": "hello world"})
	result := WriteFile{}.Execute(context.Background(), input)

	if result.IsError {
		t.Fatalf("unexpected error: %s", result.Content)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back written file: %v", err)
	}
	if string(data) != "hello world" {
		t.Errorf("file content = %q, want %q", data, "hello world")
	}
}

func TestWriteFileOverwrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	input, _ := json.Marshal(map[string]string{"path": path, "content": "new"})
	result := WriteFile{}.Execute(context.Background(), input)
	if result.IsError {
		t.Fatalf("unexpected error: %s", result.Content)
	}

	data, _ := os.ReadFile(path)
	if string(data) != "new" {
		t.Errorf("file content = %q, want %q", data, "new")
	}
}

func TestWriteFileRequiresPermission(t *testing.T) {
	if !(WriteFile{}.RequiresPermission(nil)) {
		t.Error("write_file should always require permission")
	}
}

func TestWriteFileSubjectExposesPath(t *testing.T) {
	got := WriteFile{}.Subject(json.RawMessage(`{"path":"dist/out.js","content":"x"}`))
	if got != "dist/out.js" {
		t.Errorf("Subject() = %q, want %q", got, "dist/out.js")
	}
}

// A replaced file's old text rides on the result for the clients' diff,
// with Smart Agent on or off, and only when it is text small enough to
// carry. The model's result text does not change.
func TestWriteFileCarriesWhatAReplacedFileHeld(t *testing.T) {
	for _, smart := range []bool{false, true} {
		ctx := WithSmartAgent(context.Background(), smart)
		dir := t.TempDir()
		write := func(name, content string) Result {
			input, _ := json.Marshal(map[string]string{"path": filepath.Join(dir, name), "content": content})
			return WriteFile{}.Execute(ctx, input)
		}
		seed := func(name string, data []byte) {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}

		seed("a.go", []byte("package a\n\nfunc A() {}\n"))
		res := write("a.go", "package a\n")
		if res.Before == nil || *res.Before != "package a\n\nfunc A() {}\n" {
			t.Errorf("smart=%v: a replaced file carries %v, want its old text", smart, res.Before)
		}
		if strings.Contains(res.Content, "func A()") {
			t.Errorf("smart=%v: the old text reached the model's result: %q", smart, res.Content)
		}

		if res := write("new.go", "package b\n"); res.Before != nil {
			t.Errorf("smart=%v: a created file carries old text %q", smart, *res.Before)
		}

		seed("bin.dat", []byte("ab\x00cd"))
		if res := write("bin.dat", "text"); res.Before != nil {
			t.Errorf("smart=%v: a file with a NUL carried its old bytes", smart)
		}
		seed("latin1.txt", []byte("caf\xe9"))
		if res := write("latin1.txt", "text"); res.Before != nil {
			t.Errorf("smart=%v: a file that is not UTF-8 carried its old bytes", smart)
		}

		big := strings.Repeat("x", writeBeforeMaxBytes) + "\n"
		seed("big.txt", []byte(big))
		if res := write("big.txt", "small"); res.Before != nil {
			t.Errorf("smart=%v: a file past %d bytes carried its old text", smart, writeBeforeMaxBytes)
		}
		edge := strings.Repeat("y", writeBeforeMaxBytes)
		seed("edge.txt", []byte(edge))
		if res := write("edge.txt", "small"); res.Before == nil || len(*res.Before) != writeBeforeMaxBytes {
			t.Errorf("smart=%v: a file of exactly %d bytes did not carry its old text", smart, writeBeforeMaxBytes)
		}
	}
}
