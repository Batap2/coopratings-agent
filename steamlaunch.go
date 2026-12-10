package main

// Steam launch options. Some Steam games hold several things played on their
// own, each with its own exe: To the Moon (app 206440) and its two Minisodes.
// Steam runs them all under the game's app ID, but its launch options tie
// each extra exe to the DLC it requires ("ownsdlc"). The app reads them from
// Steam's local cache (appcache\appinfo.vdf, binary), once per new exe, and
// sends that DLC's ID; the server then decides whether it is a game of its
// own (IGDB) or still the game (artbook, licence, developer build…).
//
// appinfo.vdf: magic, universe, [v29: offset of the key table], then per app:
// app ID, size, 60 bytes of header, binary key-values. App ID 0 ends the list.

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	appinfoV28 = 0x07564428
	appinfoV29 = 0x07564429 // keys in a table at the end of the file
)

// steamLaunch is one launch option of a Steam game.
type steamLaunch struct {
	Exe    string // relative to the game's folder
	Type   string // default, option1, editor, server, vr…
	OSList string // "windows", "macos,linux"… ("" = all)
	DLC    []int  // ownsdlc: DLCs this option requires
}

// steamToolLaunch: launch types that are another way to run the same game,
// or a tool, never a game of their own.
var steamToolLaunch = map[string]bool{
	"editor": true, "server": true, "manual": true, "benchmark": true, "config": true, "safemode": true,
	"vr": true, "othervr": true, "openvroverlay": true, "osvr": true,
}

// steamLaunchDLC returns the DLC that the launch options of Steam game appID
// tie to this exe, or 0: the game's own exe, an exe tied to several DLCs
// (licences: "Full Game ownership", "Free Weekend"), a tool or a VR mode, an
// exe not listed, or a cache that cannot be read.
func steamLaunchDLC(appID int, exePath string) int {
	rel := steamRelPath(exePath)
	root := steamPath()
	if appID <= 0 || rel == "" || root == "" {
		return 0
	}
	launch, err := readSteamLaunch(filepath.Join(root, "appcache", "appinfo.vdf"), appID)
	if err != nil {
		return 0
	}
	return launchDLC(launch, rel)
}

// steamRelPath returns the exe's path inside its Steam game folder
// (…\steamapps\common\<game>\<path>), lowercase, or "".
func steamRelPath(exePath string) string {
	p := strings.ToLower(filepath.Clean(exePath))
	const marker = `\steamapps\common\`
	i := strings.Index(p, marker)
	if i < 0 {
		return ""
	}
	rest := p[i+len(marker):]
	j := strings.Index(rest, `\`)
	if j < 0 {
		return ""
	}
	return rest[j+1:]
}

// launchDLC applies the rules of steamLaunchDLC to launch options already
// read; rel as given by steamRelPath.
func launchDLC(launch []steamLaunch, rel string) int {
	dlc := 0
	for _, l := range launch {
		if l.OSList != "" && !strings.Contains(l.OSList, "windows") {
			continue
		}
		exe := strings.TrimLeft(strings.ToLower(strings.ReplaceAll(l.Exe, "/", `\`)), `\`)
		if exe == "" || filepath.Clean(strings.TrimPrefix(exe, `.\`)) != rel {
			continue
		}
		if len(l.DLC) == 0 {
			return 0 // also the game's own exe
		}
		if steamToolLaunch[l.Type] {
			continue
		}
		if len(l.DLC) > 1 || dlc != 0 && dlc != l.DLC[0] {
			return 0
		}
		dlc = l.DLC[0]
	}
	return dlc
}

// readSteamLaunch reads the launch options of one app from appinfo.vdf,
// skipping the other apps without reading them.
func readSteamLaunch(path string, appID int) ([]steamLaunch, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var head [16]byte
	if _, err := io.ReadFull(f, head[:8]); err != nil {
		return nil, err
	}
	pos := int64(8)
	var table int64 = -1
	switch binary.LittleEndian.Uint32(head[:4]) {
	case appinfoV28:
	case appinfoV29:
		if _, err := io.ReadFull(f, head[8:16]); err != nil {
			return nil, err
		}
		table, pos = int64(binary.LittleEndian.Uint64(head[8:16])), 16
	default:
		return nil, errors.New("appinfo.vdf : format inconnu")
	}
	var entry [8]byte
	for {
		if _, err := f.ReadAt(entry[:], pos); err != nil {
			return nil, err
		}
		id := binary.LittleEndian.Uint32(entry[:4])
		size := int64(binary.LittleEndian.Uint32(entry[4:]))
		if id == 0 {
			return nil, errors.New("appinfo.vdf : jeu absent")
		}
		pos += 8
		if int(id) != appID {
			pos += size
			continue
		}
		if size < 60 || size > 16<<20 {
			return nil, errors.New("appinfo.vdf : taille invalide")
		}
		body := make([]byte, size)
		if _, err := f.ReadAt(body, pos); err != nil {
			return nil, err
		}
		var keys []string
		if table >= 0 {
			if keys, err = readKeyTable(f, table); err != nil {
				return nil, err
			}
		}
		kv, _, err := parseBinaryKV(body, 60, keys, 0)
		if err != nil {
			return nil, err
		}
		return launchOptions(kv), nil
	}
}

// readKeyTable reads the v29 key table: a count, then null-terminated keys.
func readKeyTable(f *os.File, off int64) ([]string, error) {
	r := bufio.NewReader(io.NewSectionReader(f, off, 1<<40))
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	if n > 1<<20 {
		return nil, errors.New("appinfo.vdf : table invalide")
	}
	keys := make([]string, 0, n)
	for i := uint32(0); i < n; i++ {
		s, err := r.ReadString(0)
		if err != nil {
			return nil, err
		}
		keys = append(keys, s[:len(s)-1])
	}
	return keys, nil
}

type kvMap map[string]any

// parseBinaryKV parses Valve's binary key-values from b[i:] up to the end
// of the current map. keys: v29 key table (nil: keys are inline strings).
func parseBinaryKV(b []byte, i int, keys []string, depth int) (kvMap, int, error) {
	bad := errors.New("appinfo.vdf : données invalides")
	if depth > 32 {
		return nil, i, bad
	}
	out := kvMap{}
	for {
		if i >= len(b) {
			return nil, i, bad
		}
		t := b[i]
		i++
		if t == 0x08 || t == 0x0B {
			return out, i, nil
		}
		var key string
		if keys != nil {
			if i+4 > len(b) {
				return nil, i, bad
			}
			k := int(int32(binary.LittleEndian.Uint32(b[i:])))
			if k < 0 || k >= len(keys) {
				return nil, i, bad
			}
			key, i = keys[k], i+4
		} else {
			j := indexZero(b, i)
			if j < 0 {
				return nil, i, bad
			}
			key, i = string(b[i:j]), j+1
		}
		switch t {
		case 0x00:
			child, next, err := parseBinaryKV(b, i, keys, depth+1)
			if err != nil {
				return nil, next, err
			}
			out[key], i = child, next
		case 0x01:
			j := indexZero(b, i)
			if j < 0 {
				return nil, i, bad
			}
			out[key], i = string(b[i:j]), j+1
		case 0x02, 0x03, 0x04, 0x06:
			if i+4 > len(b) {
				return nil, i, bad
			}
			if t == 0x02 {
				out[key] = int(int32(binary.LittleEndian.Uint32(b[i:])))
			}
			i += 4
		case 0x07, 0x0A:
			if i+8 > len(b) {
				return nil, i, bad
			}
			out[key] = int(int64(binary.LittleEndian.Uint64(b[i:])))
			i += 8
		default:
			return nil, i, bad
		}
	}
}

func indexZero(b []byte, from int) int {
	for j := from; j < len(b); j++ {
		if b[j] == 0 {
			return j
		}
	}
	return -1
}

// launchOptions extracts appinfo → config → launch.
func launchOptions(kv kvMap) []steamLaunch {
	sub := func(m kvMap, k string) kvMap { c, _ := m[k].(kvMap); return c }
	str := func(m kvMap, k string) string { s, _ := m[k].(string); return s }
	var out []steamLaunch
	for _, v := range sub(sub(sub(kv, "appinfo"), "config"), "launch") {
		e, ok := v.(kvMap)
		if !ok {
			continue
		}
		cfg := sub(e, "config")
		l := steamLaunch{Exe: str(e, "executable"), Type: strings.ToLower(str(e, "type")), OSList: strings.ToLower(str(cfg, "oslist"))}
		switch d := cfg["ownsdlc"].(type) {
		case int:
			l.DLC = append(l.DLC, d)
		case string:
			for _, s := range strings.Split(d, ",") {
				if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n > 0 {
					l.DLC = append(l.DLC, n)
				}
			}
		}
		out = append(out, l)
	}
	return out
}
