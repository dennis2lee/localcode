package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
		const msg = "default_workspace is a path in a string"
		if idx, _ := checkJSON(path, data, clean); idx != nil {
			// Of two spellings ("Default_Workspace"), encoding/json kept
			// the one later in the file. Load reads the file another way;
			// this is where the value read here is.
			at, last := "default_workspace", -1
			for k, off := range idx.keys {
				if strings.EqualFold(k, at) && off > last {
					at, last = k, off
				}
			}
			return "", &configError{kind: "config", problems: []problem{idx.placeValue(at, msg)}}
		}
		return "", fmt.Errorf("config %s: %s", path, msg)
	}
	return dir, nil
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
