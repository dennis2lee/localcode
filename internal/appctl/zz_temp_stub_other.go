//go:build !windows

package appctl

// TEMPORARY, for the Windows backend's branch only: the core agent's
// stub_other.go replaces this file when the two are merged. Delete it
// then.

import "context"

type tempStub struct{}

func New(opts Options) Backend { return tempStub{} }

func (tempStub) Available() (bool, string) {
	return false, "apps on this computer work on Windows only"
}

func (tempStub) Windows(context.Context) ([]Window, error) { return nil, ErrUnavailable }

func (tempStub) Attach(context.Context, string) (Target, error) { return nil, ErrUnavailable }

func (tempStub) Presence() Presence { return Presence{} }
