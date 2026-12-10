package awssso

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A login is not stopped by AWS_PROFILE naming the profile it is about to
// write. The context is cancelled first, so no request leaves: past the
// config, the login fails on the cancel.
func TestALoginStartsWhileAWSProfileNamesAProfileNotWrittenYet(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AWS_PROFILE", "localcode-bedrock")
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(home, ".aws", "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(home, ".aws", "credentials"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Login(ctx, "https://example.awsapps.com/start", "us-east-1", func(DeviceAuth) {})
	if err == nil || strings.Contains(err.Error(), "load AWS config") {
		t.Errorf("the login: %v", err)
	}
	if _, err := ListAccounts(ctx, "us-east-1", "token"); err == nil || strings.Contains(err.Error(), "load AWS config") {
		t.Errorf("the account list: %v", err)
	}
}

// A profile's header in a comment is not the profile.
func TestAProfileNamedInACommentIsStillWritten(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".aws", "config")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# [profile localcode-bedrock]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	write := func() {
		if err := WriteProfile(home, "localcode-bedrock", "https://example.awsapps.com/start", "us-east-1", "111122223333", "Admin", "us-west-2"); err != nil {
			t.Fatal(err)
		}
	}
	write()
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "sso_start_url") {
		t.Fatalf("not written:\n%s", data)
	}
	// The control: once written, the profile is left as it is.
	write()
	if again, _ := os.ReadFile(path); string(again) != string(data) {
		t.Errorf("written twice:\n%s", again)
	}
}
