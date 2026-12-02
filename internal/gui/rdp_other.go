//go:build gui && !windows

package gui

import (
	webview "github.com/webview/webview_go"

	"localcode/internal/rdp"
)

// startRDP does nothing off Windows: the remote desktop panel is Windows'
// own Remote Desktop client.
func startRDP(webview.WebView) {}

// RDPHost is nil off Windows.
func RDPHost() rdp.Host { return nil }

// RDPHostEnv is "" off Windows.
func RDPHostEnv() string { return "" }
