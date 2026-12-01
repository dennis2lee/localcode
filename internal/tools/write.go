package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"
)

type WriteFile struct{}

func (WriteFile) Name() string { return "write_file" }
func (WriteFile) Description() string {
	return "Create a new file or overwrite an existing one with the given content."
}
func (WriteFile) smartDescription() string {
	return "Create a new file, or replace an existing one entirely with the given content. " +
		"Overwriting discards everything the file held — to change part of a file, use edit. " +
		"The result says whether the file was created or replaced, and how many lines it had before."
}
func (WriteFile) InputSchema() json.RawMessage {
	return schema(`{"path":{"type":"string"},"content":{"type":"string"}}`, "path", "content")
}
func (w WriteFile) DescriptionFor(ctx context.Context) string {
	if smartAgent(ctx) {
		return w.smartDescription()
	}
	return w.Description()
}
func (w WriteFile) InputSchemaFor(ctx context.Context) json.RawMessage { return w.InputSchema() }
func (WriteFile) RequiresPermission(json.RawMessage) bool              { return true }

// OutsideClass: writing, the half of the boundary worth asking about
// every time. See outside.go.
func (WriteFile) OutsideClass() OutsideClass { return OutsideWrite }

// Subject exposes the target file path as the permission-rule pattern
// subject, so config can e.g. allow writes under "dist/*" while asking
// for everything else.
func (WriteFile) Subject(input json.RawMessage) string {
	var args struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(input, &args)
	return args.Path
}

func (WriteFile) Execute(ctx context.Context, input json.RawMessage) Result {
	var args struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(input, &args); err != nil {
		return Result{Content: fmt.Sprintf("invalid input: %v", err), IsError: true}
	}

	path := resolve(ctx, args.Path)
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Result{Content: fmt.Sprintf("mkdir %s: %v", dir, err), IsError: true}
		}
	}

	// Read before the write, so the report can say what was there. Under
	// Smart Agent only: this is a whole extra read of the file on a path
	// that did not need one, and it is worth it for the one thing it can
	// say — a model that reached for write_file when it meant edit has
	// just discarded a file it had read part of, and "wrote 412 bytes"
	// looks exactly like success. "replaced a 340-line file with 12 lines"
	// does not.
	//
	// And, with or without Smart Agent, what a replaced file held, for the
	// clients to draw what changed (see Result.Before). Read only when the
	// file is small enough to carry, so a write over a large file costs no
	// read it did not already have.
	replaced := -1
	var before *string
	if smartAgent(ctx) {
		if old, err := os.ReadFile(path); err == nil {
			replaced = len(splitLines(string(old)))
			before = beforeText(old)
		}
	} else if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() <= writeBeforeMaxBytes {
		if old, err := os.ReadFile(path); err == nil {
			before = beforeText(old)
		}
	}

	if err := os.WriteFile(path, []byte(args.Content), 0o644); err != nil {
		return Result{Content: fmt.Sprintf("write %s: %v", args.Path, err), IsError: true}
	}
	if !smartAgent(ctx) {
		return Result{Content: fmt.Sprintf("wrote %d bytes to %s", len(args.Content), args.Path), Before: before}
	}
	now := len(splitLines(args.Content))
	if replaced < 0 {
		return Result{Content: fmt.Sprintf("created %s: %d line(s), %d bytes", args.Path, now, len(args.Content))}
	}
	return Result{Content: fmt.Sprintf("replaced %s entirely: it had %d line(s), it now has %d (%d bytes). "+
		"Everything the file previously held is gone.", args.Path, replaced, now, len(args.Content)), Before: before}
}

// writeBeforeMaxBytes is the largest file whose old text a write_file
// carries for the clients to diff. Both clients draw no diff past 400
// lines, and the text is stored in the session log next to the new
// content: 64 KiB holds 400 lines of ordinary code with room to spare,
// and keeps one write from adding a large file to the log twice.
const writeBeforeMaxBytes = 64 << 10

// beforeText is a replaced file's old content as Result.Before carries
// it, or nil when it should not be carried: past writeBeforeMaxBytes, or
// not text (a NUL, or bytes that are not UTF-8), which no line diff can
// show.
func beforeText(old []byte) *string {
	if len(old) > writeBeforeMaxBytes || bytes.IndexByte(old, 0) >= 0 || !utf8.Valid(old) {
		return nil
	}
	s := string(old)
	return &s
}
