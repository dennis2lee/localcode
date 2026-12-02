//go:build gui && !darwin && !windows

package gui

import "errors"

// Elsewhere the page uses the browser engine's own clipboard
// (navigator.clipboard), and nothing is bound.

func clipboardRead() (string, error)   { return "", errors.New("no clipboard here") }
func clipboardWrite(text string) error { return errors.New("no clipboard here") }

const clipboardAvailable = false
