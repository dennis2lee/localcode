package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// A config written back keeps its keys in the order the file had them.
// Every writer reads an object into a Go map, which encoding/json writes
// sorted, so before this a toggle alphabetised the whole file.

func writeConfigFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readConfigFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func keysOf(t *testing.T, data string) []string {
	t.Helper()
	keys, ok := objectKeys([]byte(data))
	if !ok {
		t.Fatalf("not an object:\n%s", data)
	}
	return keys
}

func sameKeys(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// A toggle on a file with no comments changes the one value and leaves
// every other byte as it was: the keys' order, and the indentation the
// person chose.
func TestAToggleLeavesTheRestOfTheFileAsItWas(t *testing.T) {
	const before = "{\n" +
		"    \"providers\": {\"local\": {\"type\": \"openai-compat\"}},\n" +
		"    \"default_profile\": \"main\",\n" +
		"    \"browser\": false,\n" +
		"    \"auto_update\": true\n" +
		"}\n"
	path := writeConfigFile(t, before)
	if err := SetBrowserInFile(path, true); err != nil {
		t.Fatal(err)
	}
	const want = "{\n" +
		"    \"providers\": {\"local\": {\"type\": \"openai-compat\"}},\n" +
		"    \"default_profile\": \"main\",\n" +
		"    \"browser\": true,\n" +
		"    \"auto_update\": true\n" +
		"}\n"
	if got := readConfigFile(t, path); got != want {
		t.Fatalf("the file was rewritten beyond the one value:\n got:\n%s\nwant:\n%s", got, want)
	}
}

// A key the change adds goes after the keys that were there.
func TestAnAddedKeyGoesAfterTheKeysThatWereThere(t *testing.T) {
	path := writeConfigFile(t, `{
  "zeta": 1,
  "default_profile": "main",
  "alpha": 2
}
`)
	if err := SetSSHInFile(path, true); err != nil {
		t.Fatal(err)
	}
	got := readConfigFile(t, path)
	if keys, want := keysOf(t, got), []string{"zeta", "default_profile", "alpha", "ssh"}; !sameKeys(keys, want) {
		t.Fatalf("keys %v, want %v:\n%s", keys, want, got)
	}
}

// A removal cannot be spliced, so a file with no comments is written
// again whole: still in its own order, with the removed key gone.
func TestARemovalKeepsTheOrderOfWhatIsLeft(t *testing.T) {
	path := writeConfigFile(t, `{
  "zeta": 1,
  "mcpServers": {"b": {"command": "b"}, "a": {"command": "a"}},
  "default_profile": "main",
  "alpha": 2
}
`)
	// Writing the servers back moves them from Claude Code's spelling to
	// mcp_servers, which removes "mcpServers".
	if err := UpdateMCPServersInFile(path, func(servers map[string]MCPServerConfig) error { return nil }); err != nil {
		t.Fatal(err)
	}
	got := readConfigFile(t, path)
	if keys, want := keysOf(t, got), []string{"zeta", "default_profile", "alpha", "mcp_servers"}; !sameKeys(keys, want) {
		t.Fatalf("keys %v, want %v:\n%s", keys, want, got)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(got), &raw); err != nil {
		t.Fatal(err)
	}
	if names, want := keysOf(t, string(raw["mcp_servers"])), []string{"b", "a"}; !sameKeys(names, want) {
		t.Fatalf("servers %v, want %v", names, want)
	}
}

// localcode mcp add and remove keep the other servers where they were.
func TestTheMCPWriterKeepsTheServersInTheirOrder(t *testing.T) {
	path := writeConfigFile(t, `{
  "mcp_servers": {
    "zeta": {"command": "z"},
    "alpha": {"command": "a"},
    "mid": {"command": "m"}
  }
}
`)
	servers := func() []string {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(readConfigFile(t, path)), &raw); err != nil {
			t.Fatal(err)
		}
		return keysOf(t, string(raw["mcp_servers"]))
	}

	if err := UpdateMCPServersInFile(path, func(s map[string]MCPServerConfig) error {
		s["beta"] = MCPServerConfig{Command: "b"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := servers(), []string{"zeta", "alpha", "mid", "beta"}; !sameKeys(got, want) {
		t.Fatalf("after add: %v, want %v", got, want)
	}

	if err := UpdateMCPServersInFile(path, func(s map[string]MCPServerConfig) error {
		delete(s, "alpha")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, want := servers(), []string{"zeta", "mid", "beta"}; !sameKeys(got, want) {
		t.Fatalf("after remove: %v, want %v", got, want)
	}
}

// A writer that changes one entry inside a section (a permission rule
// for one tool) keeps the section's other entries in their order.
func TestASectionWriterKeepsTheSectionsOrder(t *testing.T) {
	path := writeConfigFile(t, `{
  "permission": {
    "write_file": [{"match": "*", "decision": "ask"}],
    "bash": [{"match": "ls *", "decision": "allow"}]
  }
}
`)
	if err := AddPermissionRuleToFile(path, "read_file", PermissionRule{Match: "*", Decision: DecisionAllow}); err != nil {
		t.Fatal(err)
	}
	if err := AddPermissionRuleToFile(path, "bash", PermissionRule{Match: "pwd", Decision: DecisionAllow}); err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(readConfigFile(t, path)), &raw); err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(t, string(raw["permission"])), []string{"write_file", "bash", "read_file"}; !sameKeys(got, want) {
		t.Fatalf("permission tools %v, want %v", got, want)
	}
}

func TestObjectKeysListsAKeyWrittenTwiceOnce(t *testing.T) {
	keys, ok := objectKeys([]byte(`{"b": 1, "a": {"x": 1}, "b": 2}`))
	if !ok || !sameKeys(keys, []string{"b", "a"}) {
		t.Fatalf("got %v %v", keys, ok)
	}
	if _, ok := objectKeys([]byte(`[1, 2]`)); ok {
		t.Fatal("an array is not an object")
	}
}

func TestMarshalOrderedPutsNewKeysLastAndSorted(t *testing.T) {
	m := map[string]json.RawMessage{"c": json.RawMessage(`3`), "new2": json.RawMessage(`5`), "a": json.RawMessage(`1`), "new1": json.RawMessage(`4`)}
	out, err := marshalOrdered([]string{"c", "gone", "a"}, m)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"c":3,"a":1,"new1":4,"new2":5}`; string(out) != want {
		t.Fatalf("got %s, want %s", out, want)
	}
}
