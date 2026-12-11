package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrimLog(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	cutoff := now.AddDate(0, -6, 0)
	stamp := func(t time.Time) string { return t.Format("2006/01/02 15:04:05") }
	old, recent := stamp(now.AddDate(0, -7, 0)), stamp(now.AddDate(0, -1, 0))

	path := filepath.Join(dir, "agent.log")
	os.WriteFile(path, []byte(old+" démarrage\n"+old+" erreur :\nsuite sans date\n"+recent+" début : Hades\n"+recent+" fin : Hades"), 0o600)
	trimLog(path, cutoff)
	if b, _ := os.ReadFile(path); string(b) != recent+" début : Hades\n"+recent+" fin : Hades" {
		t.Errorf("lignes anciennes non retirées : %q", b)
	}

	// Already recent: left untouched.
	content := recent + " démarrage\n"
	os.WriteFile(path, []byte(content), 0o600)
	trimLog(path, cutoff)
	if b, _ := os.ReadFile(path); string(b) != content {
		t.Errorf("fichier récent modifié : %q", b)
	}

	// Only old lines: the file goes.
	oldFile := filepath.Join(dir, "agent.log.old")
	os.WriteFile(oldFile, []byte(old+" démarrage\n"+old+" fin\n"), 0o600)
	trimLog(oldFile, cutoff)
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Error("fichier entièrement ancien non supprimé")
	}
	trimLog(filepath.Join(dir, "absent.log"), cutoff) // no panic
}
