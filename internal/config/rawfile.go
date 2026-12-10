package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"localcode/internal/filelock"
)

// This file is the package's one "surgical config.json writer" primitive
// (updateRawConfig/updateRawSection) plus every public function built on
// top of it. Each of these rewrites exactly one top-level key (or one field
// inside one top-level key) and leaves everything else in the file — keys
// this build doesn't even know about included — byte-for-byte alone.

// updateRawConfig rewrites path by parsing it as a raw JSON object, letting
// mutate change exactly the keys it cares about, and writing the result back
// atomically. Unknown keys survive untouched — every writer in this package
// is built on this primitive specifically so a field a newer (or older)
// version added isn't silently dropped by a full Config-struct round-trip.
//
// The write is temp-file + rename so a crash or full disk can never leave a
// truncated config.json, and the file is created 0o600 because it can hold
// provider API keys and headers, and MCP auth headers.
//
// The read and the write are one step, under a lock in this process and a
// lock file beside the config that other processes take too. Without
// them, two settings changed at once each read the file before either
// wrote it, both answered "saved", and the second write dropped the
// first change, in one daemon or across two on one home. (Found by
// review.)
func updateRawConfig(path string, mutate func(raw map[string]json.RawMessage) error) error {
	configWriteMu.Lock()
	defer configWriteMu.Unlock()
	release, err := lockConfigFile(path)
	if err != nil {
		return err
	}
	defer release()

	raw := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		// Comments are blanked to spaces of the same length, so the
		// offsets below still point into the original bytes. See
		// jsonc.go.
		clean := stripComments(data)
		if err := json.Unmarshal(clean, &raw); err != nil {
			// Where and why, as the loader says it.
			if _, perr := checkJSON(path, data, clean); perr != nil {
				return perr
			}
			return fmt.Errorf("parse config %s: %w", path, err)
		}
		// A file that is only null loads as an empty config, and
		// unmarshals to no map at all: the first key set into it
		// panicked. (Found by review.)
		if raw == nil {
			raw = map[string]json.RawMessage{}
		}
	case !os.IsNotExist(err):
		return fmt.Errorf("read config %s: %w", path, err)
	}

	before := map[string]json.RawMessage{}
	for k, v := range raw {
		before[k] = v
	}
	if err := mutate(raw); err != nil {
		return err
	}

	// A file is rewritten key by key rather than re-marshalled: only the
	// keys whose values changed are replaced, in the original text. A
	// re-marshal drops every comment, which is the one thing this must
	// not do (somebody writes notes into their config and the first
	// /smart-agent silently eats them), and it sorts the keys and
	// re-indents the rest, so a diff of one toggle showed the whole file
	// moving.
	if len(data) > 0 {
		if out, ok := spliceKeys(data, before, raw); ok {
			return writeFileAtomic(path, out)
		}
		// A shape the splice cannot edit safely: a key being removed, or
		// a file it could not scan. Better to say so than to rewrite a
		// commented file and take the comments with it.
		if hasComments(data) {
			return fmt.Errorf("config %s has comments and this change cannot be made without rewriting it; "+
				"edit the file by hand, or remove the comments", path)
		}
		// With no comments to lose it is re-marshalled, in the order
		// the file had its keys.
		order, _ := objectKeys(data)
		ordered, err := marshalOrdered(order, raw)
		if err != nil {
			return fmt.Errorf("marshal config: %w", err)
		}
		out, err := json.MarshalIndent(json.RawMessage(ordered), "", "  ")
		if err != nil {
			return fmt.Errorf("marshal config: %w", err)
		}
		return writeFileAtomic(path, append(out, '\n'))
	}

	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	out = append(out, '\n')
	return writeFileAtomic(path, out)
}

// writeFileAtomic is the temp-file + rename this package has always used:
// a crash or a full disk can never leave a truncated config.json, and the
// file is created 0o600 because it can hold provider API keys and
// headers, and MCP auth headers.
// configWriteMu serializes this process's config writes. See
// updateRawConfig.
var configWriteMu sync.Mutex

// configLockWait is how long a write waits for another process's.
var configLockWait = 2 * time.Second

// lockConfigFile takes the lock other processes writing path take: a file
// of its own beside it, which stays, because the write renames a new file
// over path and a lock on path would be a lock on the old one.
//
// Busy past the wait is an error, so nothing is written and the change is
// reported as not saved. Any other failure to lock (a directory not made
// yet, a file system without locks) leaves the in-process lock as all
// there is, rather than refusing every settings change.
func lockConfigFile(path string) (func(), error) {
	release, err := filelock.Hold(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock"), 0o600, configLockWait)
	if errors.Is(err, filelock.ErrBusy) {
		return nil, fmt.Errorf("could not write %s: another localcode was writing it for over %s", path, configLockWait)
	}
	if err != nil {
		return func() {}, nil
	}
	return release, nil
}

func writeFileAtomic(path string, out []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temp config: %w", err)
	}
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	return os.Rename(tmpName, path)
}

// updateRawSection rewrites only the named top-level key of the config at
// path, decoding it into a map[string]json.RawMessage (an empty map if the
// key was absent), letting update mutate that block, then re-encoding it
// back under the same key. This is the shape every "surgical" writer in this
// package needs — object in, mutate, object out — without each one hand
// re-implementing the marshal/unmarshal boilerplate.
func updateRawSection(path, key string, update func(block map[string]json.RawMessage) error) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		block := map[string]json.RawMessage{}
		var order []string
		rawBlock, ok := raw[key]
		var decision string
		switch {
		case !ok || bytes.Equal(bytes.TrimSpace(rawBlock), []byte("null")):
			// null is no block. Decoded, it left block nil, and the
			// first write into it panicked. (Found by review.)
		case key == "permission" && json.Unmarshal(rawBlock, &decision) == nil:
			// "permission": "ask" is {"*": "ask"} (see
			// Config.UnmarshalJSON), written out as that so a rule can
			// be added to it. Refused before, so "always" on a file in
			// that form failed to save. (Found by review.)
			block["*"] = rawBlock
			order = []string{"*"}
		default:
			if err := json.Unmarshal(rawBlock, &block); err != nil {
				return fmt.Errorf("parse %s in %s: %w", key, path, err)
			}
			order, _ = objectKeys(rawBlock)
		}
		if err := update(block); err != nil {
			return err
		}
		encoded, err := marshalOrdered(order, block)
		if err != nil {
			return fmt.Errorf("marshal %s: %w", key, err)
		}
		raw[key] = encoded
		return nil
	})
}

// UpdateMCPServersInFile rewrites only the "mcp_servers" key of the JSON
// config at path, leaving every other top-level key intact — including
// keys this version of localcode doesn't know about, which a full
// Config-struct round-trip would silently drop. Used by `localcode mcp
// add/remove`. A missing file starts from an empty object; update receives
// the current entries (never nil) and mutates them in place. update may
// return an error (e.g. "server not found") to abort the whole operation —
// nothing is written in that case.
func UpdateMCPServersInFile(path string, update func(servers map[string]MCPServerConfig) error) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		servers := map[string]MCPServerConfig{}
		// The servers in the order the file lists them, mcp_servers
		// first, so writing one back does not alphabetise the rest.
		var order []string
		// "mcp" (opencode's) and "mcpServers" (Claude Code's) are other
		// spellings of the same block, and the loader reads all three as one
		// list. So this does: the servers are the union, and what is written
		// back goes under mcp_servers with the other spellings removed.
		// Working on mcp_servers alone left "mcp remove" unable to find a
		// server the loader sees under another spelling, and made "mcp add"
		// start a second block beside it.
		var otherSpellings []string
		for _, key := range []string{"mcp_servers", "mcp", "mcpServers"} {
			rawBlock, ok := raw[key]
			if !ok {
				continue
			}
			var block map[string]MCPServerConfig
			if err := json.Unmarshal(rawBlock, &block); err != nil {
				return fmt.Errorf("parse %s in %s: %w", key, path, err)
			}
			names, _ := objectKeys(rawBlock)
			order = append(order, names...)
			for name, sc := range block {
				if _, twice := servers[name]; twice {
					return fmt.Errorf("server %q is in %q and in another spelling of mcp_servers in %s; keep one of them", name, key, path)
				}
				servers[name] = sc
			}
			if key != "mcp_servers" {
				otherSpellings = append(otherSpellings, key)
			}
		}

		if err := update(servers); err != nil {
			return err
		}
		for _, key := range otherSpellings {
			delete(raw, key)
		}

		if len(servers) == 0 {
			delete(raw, "mcp_servers")
			return nil
		}
		entries := make(map[string]json.RawMessage, len(servers))
		for name, sc := range servers {
			entry, err := json.Marshal(sc)
			if err != nil {
				return fmt.Errorf("marshal mcp_servers: %w", err)
			}
			entries[name] = entry
		}
		encoded, err := marshalOrdered(order, entries)
		if err != nil {
			return fmt.Errorf("marshal mcp_servers: %w", err)
		}
		raw["mcp_servers"] = encoded
		return nil
	})
}

// AddPermissionRuleToFile appends one rule to path's "permission" map for
// toolName, creating the file and the map as needed. It rewrites only the
// "permission" key and leaves every other key in the file byte-for-byte
// alone, so a field this build doesn't know about (a typo, a newer
// version's setting) isn't silently dropped when the user picks "always
// allow".
//
// The rule is appended rather than inserted because ToolPermission
// resolves with last-match-wins: a later rule is what overrides an earlier
// broader one.
func AddPermissionRuleToFile(path, toolName string, rule PermissionRule) error {
	return updateRawSection(path, "permission", func(block map[string]json.RawMessage) error {
		perms, err := decodePermissions(block)
		if err != nil {
			return fmt.Errorf("parse permission in %s: %w", path, err)
		}
		addRule(perms, toolName, rule)
		return encodePermissions(block, perms)
	})
}

// RemovePermissionRuleFromFile removes all rules from path's "permission"
// map for toolName, matched by exact (Match, Decision). It leaves every
// other key untouched, the same surgical approach as AddPermissionRuleToFile.
// Removing the last rule for a tool drops that tool's key entirely rather
// than leaving an empty array behind.
func RemovePermissionRuleFromFile(path, toolName string, rule PermissionRule) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil // no file, nothing to remove
	}
	return updateRawSection(path, "permission", func(block map[string]json.RawMessage) error {
		perms, err := decodePermissions(block)
		if err != nil {
			return fmt.Errorf("parse permission in %s: %w", path, err)
		}
		removeRule(perms, toolName, rule)
		return encodePermissions(block, perms)
	})
}

// SetSkipPermissionsInFile writes the top-level "skip_permissions" key,
// leaving every other key untouched. See Config.SkipPermissions.
func SetSkipPermissionsInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal skip_permissions: %w", err)
		}
		raw["skip_permissions"] = encoded
		return nil
	})
}

// SetAutoDelegateEnabledInFile flips only the "enabled" field inside the
// top-level "auto_delegate" block at path, leaving the rest of that block
// (agent, match) and every other key in the file untouched.
//
// Enabling when no auto_delegate block exists yet writes one with just
// {"enabled": true} and no agent. That config is inert (Validate rejects an
// agent-less block, and MatchesPrompt with no patterns delegates nothing),
// which is why callers are expected to tell the user that a block still has
// to be filled in — writing a guessed agent name here would be worse.
func SetAutoDelegateEnabledInFile(path string, enabled bool) error {
	return updateAutoDelegateInFile(path, func(block map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal auto_delegate.enabled: %w", err)
		}
		block["enabled"] = encoded
		return nil
	})
}

// SetAutoDelegateTargetInFile writes which agent handles delegated prompts
// and which prompts qualify, leaving "enabled" — and any key this build
// doesn't know about — exactly as it was. The counterpart to
// SetAutoDelegateEnabledInFile, which changes only the switch.
//
// An empty match list is written as an empty array rather than omitted: it
// means "delegate nothing", which is a real choice someone can make from a
// settings panel, and dropping the key would instead read as "unset".
func SetAutoDelegateTargetInFile(path, agent string, match []string) error {
	return updateAutoDelegateInFile(path, func(block map[string]json.RawMessage) error {
		encodedAgent, err := json.Marshal(agent)
		if err != nil {
			return fmt.Errorf("marshal auto_delegate.agent: %w", err)
		}
		block["agent"] = encodedAgent

		if match == nil {
			match = []string{}
		}
		encodedMatch, err := json.Marshal(match)
		if err != nil {
			return fmt.Errorf("marshal auto_delegate.match: %w", err)
		}
		block["match"] = encodedMatch
		return nil
	})
}

// updateAutoDelegateInFile rewrites only the named keys inside the top-level
// "auto_delegate" object, leaving the rest of that block and every other key
// in the file untouched.
func updateAutoDelegateInFile(path string, update func(block map[string]json.RawMessage) error) error {
	return updateRawSection(path, "auto_delegate", update)
}

// SetSmartAgentInFile writes the top-level "smart_agent" key, leaving
// every other key untouched. See Config.SmartAgent.
func SetSmartAgentInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal smart_agent: %w", err)
		}
		raw["smart_agent"] = encoded
		return nil
	})
}

// SetBrowserInFile writes the top-level "browser" key, leaving every other
// key untouched.
func SetBrowserInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal browser: %w", err)
		}
		raw["browser"] = encoded
		return nil
	})
}

// SetSSHInFile writes the top-level "ssh" key, leaving every other key
// untouched.
func SetSSHInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal ssh: %w", err)
		}
		raw["ssh"] = encoded
		return nil
	})
}

// SetBrowserRestoreInFile writes the top-level "browser_restore" key,
// leaving every other key untouched.
func SetBrowserRestoreInFile(path string, enabled bool) error {
	return setBoolInFile(path, "browser_restore", enabled)
}

// SetSSHRestoreInFile writes the top-level "ssh_restore" key, leaving
// every other key untouched.
func SetSSHRestoreInFile(path string, enabled bool) error {
	return setBoolInFile(path, "ssh_restore", enabled)
}

// SetTranslateInFile writes the top-level "translate" block, leaving
// every other key untouched.
func SetTranslateInFile(path, agent, target string) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(TranslateConfig{Agent: agent, Target: target})
		if err != nil {
			return fmt.Errorf("marshal translate: %w", err)
		}
		raw["translate"] = encoded
		return nil
	})
}

// SetRDPInFile writes the top-level "rdp" key, leaving every other key
// untouched.
func SetRDPInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal rdp: %w", err)
		}
		raw["rdp"] = encoded
		return nil
	})
}

// SetAppsInFile writes the top-level "apps" key, leaving every other key
// untouched.
func SetAppsInFile(path string, enabled bool) error {
	return setBoolInFile(path, "apps", enabled)
}

// SetPowerShellInFile writes the top-level "powershell" key, leaving every
// other key untouched.
func SetPowerShellInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal powershell: %w", err)
		}
		raw["powershell"] = encoded
		return nil
	})
}

// SetOrchestrateInFile writes the top-level "orchestrate" key, leaving
// every other key untouched.
//
// A top-level boolean rather than a block, deliberately: everything a run
// is bounded by is a constant in the code and stated in the tool's own
// description, so there is nothing here for a file to configure and no
// nested object for a writer to get wrong.
func SetOrchestrateInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal orchestrate: %w", err)
		}
		raw["orchestrate"] = encoded
		return nil
	})
}

// SetKeepGoingInFile writes the top-level "keep_going" key, leaving
// everything else in the file alone.
func SetKeepGoingInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal keep_going: %w", err)
		}
		raw["keep_going"] = encoded
		return nil
	})
}

// SetShowThinkingInFile and SetShowTimestampsInFile write the two
// display switches, leaving everything else in the file alone.
func SetShowThinkingInFile(path string, enabled bool) error {
	return setBoolInFile(path, "show_thinking", enabled)
}

// SetFoldThinkingInFile writes "fold_thinking", leaving everything else
// in the file alone.
func SetFoldThinkingInFile(path string, enabled bool) error {
	return setBoolInFile(path, "fold_thinking", enabled)
}

func SetShowTimestampsInFile(path string, enabled bool) error {
	return setBoolInFile(path, "show_timestamps", enabled)
}

// setBoolInFile is the shape the three above share. Written once here
// rather than copied a fourth time.
func setBoolInFile(path, key string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal %s: %w", key, err)
		}
		raw[key] = encoded
		return nil
	})
}

// SetAutoCompactInFile writes the switch, and the threshold when percent
// is nonzero, so "/auto-compact 70" is one write rather than two chances
// to fail halfway.
// SetRepeatLimitInFile writes repeat_limit. Zero is written as zero, not
// removed: an absent key means the default, and off is not the default.
func SetRepeatLimitInFile(path string, limit int) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(limit)
		if err != nil {
			return fmt.Errorf("marshal repeat_limit: %w", err)
		}
		raw["repeat_limit"] = encoded
		return nil
	})
}

func SetAutoCompactInFile(path string, enabled bool, percent int) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal auto_compact_enabled: %w", err)
		}
		raw["auto_compact_enabled"] = encoded
		if percent != 0 {
			p, err := json.Marshal(percent)
			if err != nil {
				return fmt.Errorf("marshal auto_compact_percent: %w", err)
			}
			raw["auto_compact_percent"] = p
		}
		return nil
	})
}

// SetModelInvocableInFile persists the switch that decides whether the
// model may run commands.
//
// Only the switch. What it lets through stays where it was written —
// model_commands here, model_invocable in each command's or skill's own
// frontmatter — because a toggle that also edited those would turn "off
// for now" into "forget what I chose".
func SetModelInvocableInFile(path string, enabled bool) error {
	return updateRawConfig(path, func(raw map[string]json.RawMessage) error {
		encoded, err := json.Marshal(enabled)
		if err != nil {
			return fmt.Errorf("marshal model_invocable: %w", err)
		}
		raw["model_invocable"] = encoded
		return nil
	})
}
