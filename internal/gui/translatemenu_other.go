//go:build gui && !windows && !darwin

package gui

import webview "github.com/webview/webview_go"

// installTranslateMenu does nothing on Linux: the window's right-click
// menu there is WebKitGTK's, and the window does not add to it. The
// terminal panels draw their own menu, with the item in it.
func installTranslateMenu(webview.WebView) {}
