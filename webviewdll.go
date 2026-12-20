package main

// WebView2Loader.dll next to the installed exe, so that Windows loads it the
// usual way.
//
// The app windows (webui.go) need this Microsoft DLL. go-webview2 first asks
// Windows for it (LoadLibrary "WebView2Loader", which looks in the exe's
// folder first). When it is not found, it maps the copy embedded in the exe
// into memory with its own loader (go-winloader), bypassing Windows: that is
// how malware hides code, and antivirus behaviour engines flag it (the app
// was deleted as a trojan by Kaspersky). The file written here is that same
// embedded copy, signed by Microsoft. If it cannot be written, go-webview2
// falls back to the in-memory copy, as before.

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/jchv/go-webview2/webviewloader"
)

const webviewLoaderName = "WebView2Loader.dll"

// writeWebViewLoader writes the DLL into dir, unless it is already there,
// unchanged (it changes only when go-webview2 is updated). Called by the
// installed copy before any window opens; the uninstall deletes it with the
// app folder.
func writeWebViewLoader(dir string) error {
	path := filepath.Join(dir, webviewLoaderName)
	if b, err := os.ReadFile(path); err == nil && bytes.Equal(b, webviewloader.WebView2Loader) {
		return nil
	}
	// Written aside then renamed: a window process never loads a truncated
	// DLL. The rename fails while a window still uses the old one; the next
	// launch tries again.
	tmp := path + ".new"
	if err := os.WriteFile(tmp, webviewloader.WebView2Loader, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
