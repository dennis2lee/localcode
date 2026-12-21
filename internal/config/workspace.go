package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// DefaultWorkspaceIn reads default_workspace from one config file, the
// person's own or the one --config names, before any other configuration
// is read: it decides which directory the rest is read in.
//
// Only that key is read, so a file that would not load for another reason
// still says where to start, and the loader says what is wrong with it
// after. A missing file says nothing. Comments are allowed, as everywhere.
func DefaultWorkspaceIn(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read config %s: %w", path, err)
	}
	var doc struct {
		DefaultWorkspace *json.RawMessage `json:"default_workspace"`
	}
	clean := stripComments(data)
	if err := json.Unmarshal(clean, &doc); err != nil {
		if _, perr := checkJSON(path, data, clean); perr != nil {
			return "", perr
		}
		return "", fmt.Errorf("parse config %s: %w", path, err)
	}
	if doc.DefaultWorkspace == nil {
		return "", nil
	}
	var dir string
	if err := json.Unmarshal(*doc.DefaultWorkspace, &dir); err != nil {
		return "", valueError(path, data, clean, "default_workspace", "default_workspace is a path in a string")
	}
	return expandIn(path, data, clean, "default_workspace", dir)
}

// WindowListenIn reads window_listen from one config file, the person's
// own or the one --config names, the way DefaultWorkspaceIn reads
// default_workspace: only that key, so the rest of the file is the
// loader's to report on. A missing file or key, or an empty value, is "".
// A value that is not host:port with a port from 1 to 65535, written as a
// plain number, or that has an IPv6 zone, is refused at its place in the
// file: a window that cannot
// say where it serves has nowhere to serve.
func WindowListenIn(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read config %s: %w", path, err)
	}
	var doc struct {
		WindowListen *json.RawMessage `json:"window_listen"`
	}
	clean := stripComments(data)
	if err := json.Unmarshal(clean, &doc); err != nil {
		if _, perr := checkJSON(path, data, clean); perr != nil {
			return "", perr
		}
		return "", fmt.Errorf("parse config %s: %w", path, err)
	}
	if doc.WindowListen == nil {
		return "", nil
	}
	const msg = `window_listen is an address and port in a string, such as "0.0.0.0:4096"`
	var addr string
	if err := json.Unmarshal(*doc.WindowListen, &addr); err != nil {
		return "", valueError(path, data, clean, "window_listen", msg)
	}
	addr, err = expandIn(path, data, clean, "window_listen", addr)
	if err != nil || addr == "" {
		return "", err
	}
	host, port, err := net.SplitHostPort(addr)
	n, perr := strconv.Atoi(port)
	if err != nil || perr != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port ||
		strings.ContainsFunc(host, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", valueError(path, data, clean, "window_listen", fmt.Sprintf("%s, not %q", msg, addr))
	}
	// A zone (fe80::1%en0) names an interface of this computer, which a
	// browser on another one cannot use, and browsers do not open such an
	// address at all.
	if strings.Contains(host, "%") {
		return "", valueError(path, data, clean, "window_listen", fmt.Sprintf("window_listen cannot be an IPv6 address with a zone, as %q is: a browser cannot open it", addr))
	}
	return addr, nil
}

// expandIn is value with its {env:NAME} placeholders substituted, as Load
// substitutes them in every string value, or the reason it cannot be,
// placed at key's value in the file.
func expandIn(path string, data, clean []byte, key, value string) (string, error) {
	out, err := expandString(value, key, osLookup)
	if err != nil {
		placed := valueError(path, data, clean, key, err.Error())
		var pi *pathIssue
		var ce *configError
		if errors.As(err, &pi) && errors.As(placed, &ce) {
			ce.problems[0].envVar, ce.problems[0].key = pi.envVar, fieldName(key)
		}
		return "", placed
	}
	return out, nil
}

// valueError is msg placed at key's value in the file, or said of the
// whole file when it cannot be indexed.
func valueError(path string, data, clean []byte, key, msg string) error {
	if idx, _ := checkJSON(path, data, clean); idx != nil {
		// Of two spellings ("Default_Workspace"), encoding/json kept
		// the one later in the file. Load reads the file another way;
		// this is where the value read here is.
		at, last := key, -1
		for k, off := range idx.keys {
			if strings.EqualFold(k, key) && off > last {
				at, last = k, off
			}
		}
		return &configError{kind: "config", problems: []problem{idx.placeValue(at, msg)}}
	}
	return fmt.Errorf("config %s: %s", path, msg)
}

// ResolveWorkspace turns a default_workspace value into the directory it
// names: an absolute path, or one that starts with "~/" for the home
// directory. A relative path is refused: relative to the directory the
// window happened to start in, it would name a different place depending
// on how the window was opened.
func ResolveWorkspace(value, home string) (string, error) {
	sep := string(filepath.Separator)
	switch {
	case value == "~" || strings.HasPrefix(value, "~/") || strings.HasPrefix(value, "~"+sep):
		if home == "" {
			return "", fmt.Errorf("default_workspace %q starts with ~, and there is no home directory", value)
		}
		return filepath.Join(home, value[1:]), nil
	case filepath.IsAbs(value):
		return filepath.Clean(value), nil
	default:
		return "", fmt.Errorf("default_workspace %q is not an absolute path or one that starts with ~/", value)
	}
}
