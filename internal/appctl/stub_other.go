//go:build !windows && !darwin

package appctl

import (
	"context"
	"fmt"
)

// Everywhere but Windows and macOS there is no backend: the windows of
// this computer are reached through each system's accessibility API and
// input, and the feature is built on both. The setting can still be on (a
// config.json shared with another machine says what that machine does);
// the model is never offered the tool and the picker answers why.

// unsupported is the reason given here.
const unsupported = "apps work on Windows and macOS only"

// supported: there is no backend here.
const supported = false

// New returns the backend for this platform, which is never available.
func New(Options) Backend { return stubBackend{} }

type stubBackend struct{}

func (stubBackend) Available() (bool, string) { return false, unsupported }

func (stubBackend) Windows(context.Context) ([]Window, error) {
	return nil, fmt.Errorf("%w: %s", ErrUnavailable, unsupported)
}

func (stubBackend) Attach(context.Context, string) (Target, error) {
	return nil, fmt.Errorf("%w: %s", ErrUnavailable, unsupported)
}

func (stubBackend) Presence() Presence { return Presence{} }
