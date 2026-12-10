package main

// Windows' own list of games: the Game Bar records every exe it recognises
// as a game (from Microsoft's list of PC games, or because the player ticked
// "Remember this is a game" in the Game Bar) under
// HKCU\System\GameConfigStore\Children, with the exe's path. Read again when
// the key changes, or every 10 minutes.

import (
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

type windowsGames struct {
	paths    map[string]bool // lowercase exe paths
	modTime  time.Time
	loadedAt time.Time
}

func (w *windowsGames) refresh() {
	k, err := registry.OpenKey(registry.CURRENT_USER, `System\GameConfigStore\Children`,
		registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		w.paths = nil
		return
	}
	defer k.Close()
	var mod time.Time
	if st, err := k.Stat(); err == nil {
		mod = st.ModTime()
	}
	if w.paths != nil && mod.Equal(w.modTime) && time.Since(w.loadedAt) < 10*time.Minute {
		return
	}
	subs, _ := k.ReadSubKeyNames(-1)
	paths := map[string]bool{}
	for _, s := range subs {
		sk, err := registry.OpenKey(k, s, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		p, _, _ := sk.GetStringValue("MatchedExeFullPath")
		sk.Close()
		if p != "" {
			paths[strings.ToLower(filepath.Clean(p))] = true
		}
	}
	w.paths, w.modTime, w.loadedAt = paths, mod, time.Now()
}

func (w *windowsGames) has(exePath string) bool {
	return w.paths[strings.ToLower(filepath.Clean(exePath))]
}
