//go:build gui && !windows

package gui

import webview "github.com/webview/webview_go"

// installTranslateMenu does nothing off Windows: the window's right-click
// menu there is WebKit's, which offers no item of a host's own.
func installTranslateMenu(webview.WebView) {}
