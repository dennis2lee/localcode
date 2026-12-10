//go:build windows

package tools

import "testing"

// "C:\*" keeps "C:", which alone is relative to the drive's current
// directory, so its fixed part has to be the drive's root.
func TestADriveRootWildcardGlobIsAQuestionAboutTheDrive(t *testing.T) {
	for pattern, want := range map[string]string{
		`C:\*`:           `C:\`,
		`C:\[W]indows\*`: `C:\`,
		`C:\Windows\*`:   `C:\Windows`,
	} {
		if got := globSubject(pattern); got != want {
			t.Errorf("globSubject(%q) = %q, want %q", pattern, got, want)
		}
	}
}
