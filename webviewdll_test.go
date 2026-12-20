package main

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/jchv/go-webview2/webviewloader"
)

// The DLL written next to the exe is the embedded one, loadable by Windows,
// rewritten only when it differs.
func TestWriteWebViewLoader(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, webviewLoaderName)

	if err := writeWebViewLoader(dir); err != nil {
		t.Fatalf("écriture : %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, webviewloader.WebView2Loader) {
		t.Fatalf("DLL écrite différente de celle de go-webview2 (%v)", err)
	}
	if _, err := os.Stat(path + ".new"); !os.IsNotExist(err) {
		t.Errorf("fichier temporaire resté : %v", err)
	}

	// Windows loads it, and it has the function go-webview2 calls.
	h, err := syscall.LoadLibrary(path)
	if err != nil {
		t.Fatalf("Windows ne charge pas la DLL : %v", err)
	}
	if _, err := syscall.GetProcAddress(h, "CreateCoreWebView2EnvironmentWithOptions"); err != nil {
		t.Errorf("fonction absente : %v", err)
	}
	syscall.FreeLibrary(h)

	// Already there and unchanged: left alone.
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	os.Chtimes(path, old, old)
	if err := writeWebViewLoader(dir); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); !st.ModTime().Equal(old) {
		t.Errorf("DLL réécrite alors qu'elle n'avait pas changé")
	}

	// Different (older go-webview2, damaged file): replaced.
	os.WriteFile(path, []byte("abîmée"), 0o644)
	if err := writeWebViewLoader(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, webviewloader.WebView2Loader) {
		t.Errorf("DLL différente non remplacée")
	}
}
