package main

// Game fingerprints: files next to the exe that give away a game, wherever
// it is installed (desktop, arbitrary folder, cracked copy...).
//
//   engines     Unity, Unreal, Godot (even with its data inside the exe),
//               GameMaker, every RPG Maker (2000 to MZ, mkxp), WOLF RPG
//               Editor, Ren'Py, Source 1 and 2, CryEngine, LÖVE, MonoGame /
//               XNA / FNA, Pygame, Haxe (HashLink, OpenFL), Defold, Cocos2d,
//               Adobe AIR, visual novel engines (KiriKiri, NScripter, Siglus,
//               YU-RIS, Artemis), HTML5 games packaged with NW.js or Electron
//               (Construct, GDevelop, TyranoBuilder, Phaser, RPG Maker MV/MZ)
//   stores      steam_api, Epic Online Services, GOG Galaxy
//   middleware  Bink, FMOD, Wwise, PhysX, DLSS / FSR / XeSS, Allegro, SFML,
//               raylib, XAudio2...
//   wrappers    ReShade, DXVK, dgVoodoo, cnc-ddraw, ENB, mod loaders: a copy
//               of a Windows graphics or input DLL next to the exe
//   cracks      steam_appid.txt, steam_emu.ini, OnlineFix.ini... (often with
//               the game's Steam app ID, which gives an exact match)
//   game APIs   DirectDraw, Direct3D 8/9, XAudio... imported by the exe
//               (peimports.go)
//   itch.io     the itch app's receipt (.itch\receipt.json.gz) in the game
//               folder: the game's exact title
//
// Electron / CEF apps (Discord-like apps, custom launchers) are flagged too:
// they use the GPU without being games, so GPU usage alone is not enough to
// select them.

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

type fingerprint struct {
	Engine     string   // recognised engine, "" if none
	Markers    []string // clues found (for the diagnostic report)
	APIs       []string // game APIs imported by the exe
	SteamAppID int      // read from crack files / steam_appid.txt
	Electron   bool
	RootDir    string // game root folder (used for its name)
	ItchTitle  string // title from the itch app's receipt
	ItchDir    string // folder of that receipt (the install folder)
}

// isGame reports whether there is at least one strong clue (engine, store,
// crack, middleware, game API).
func (f fingerprint) isGame() bool { return f.Engine != "" || len(f.Markers) > 0 || len(f.APIs) > 0 }

var (
	fpMu    sync.Mutex
	fpCache = map[string]fingerprint{}
)

func inspectExe(exePath string) fingerprint {
	key := strings.ToLower(exePath)
	fpMu.Lock()
	f, ok := fpCache[key]
	fpMu.Unlock()
	if ok {
		return f
	}
	f = computeFingerprint(exePath)
	fpMu.Lock()
	fpCache[key] = f
	fpMu.Unlock()
	return f
}

var (
	// Libraries made for games. Not SDL nor OpenAL: general multimedia
	// libraries, also used by creative software (Blender imports OpenAL,
	// video editors built on MLT ship SDL2).
	middlewareRe = regexp.MustCompile(`^(bink2?w(32|64)|fmod.*|aksoundengine.*|physx.*|nvngx_dlss.*|amd_fidelityfx.*|ffx_fsr.*|libxess|gfsdk_.*|discord_game_sdk|xinput1_\d|xinput9_1_0|xaudio2_\d|x3daudio1_\d|xapofx1_\d|d3dx9_\d+|d3dx10_\d+|d3dx11_\d+|openvr_api|allegro.*|sfml-graphics.*|raylib)\.dll$`)
	storeRe      = regexp.MustCompile(`^(steam_api(64)?|eossdk-win(32|64)-shipping|galaxy(64)?|galaxypeer(64)?|uplay_r\d.*|upc_r\d.*)\.dll$`)
	crackFileRe  = regexp.MustCompile(`^(steam_appid\.txt|steam_emu\.ini|cream_api\.ini|onlinefix\.ini|codex\.ini|rune\.ini|smartsteamemu\.ini|ali213\.ini|3dmgame\.ini|coldclientloader\.ini|steam_interfaces\.txt|.*\.cdx)$`)
	// A copy of a Windows graphics / input DLL next to an exe is a wrapper or
	// a mod loader (ReShade, DXVK, dgVoodoo, cnc-ddraw, ASI loaders): only
	// games get one. Their settings files tell the same.
	wrapperRe = regexp.MustCompile(`^((ddraw|d3d8|d3d9|d3d10|d3d11|dxgi|dinput|dinput8|opengl32)\.dll|reshade\.ini|dxvk\.conf|dgvoodoo\.conf|enbseries\.ini|ddraw\.ini)$`)
	appIDRe   = regexp.MustCompile(`(?i)\b(real)?app_?id\s*=\s*(\d{2,9})`)
)

func computeFingerprint(exePath string) fingerprint {
	var f fingerprint
	dir := filepath.Dir(exePath)
	base := strings.ToLower(filepath.Base(exePath))
	stem := strings.TrimSuffix(base, ".exe")
	f.RootDir = dir

	entries, _ := os.ReadDir(dir)
	if len(entries) > 600 { // catch-all folder (desktop...): don't read everything
		entries = entries[:600]
	}
	names := map[string]bool{}
	exts := map[string]bool{}
	for _, e := range entries {
		n := strings.ToLower(e.Name())
		names[n] = true
		if !e.IsDir() {
			exts[filepath.Ext(n)] = true
		}
	}
	has := func(n string) bool { return names[n] }
	sub := func(parts ...string) bool { return exists(filepath.Join(append([]string{dir}, parts...)...)) }

	switch {
	case has("unityplayer.dll") || has("gameassembly.dll") || has(stem+"_data"):
		f.Engine = "Unity"
	case strings.Contains(base, "-win64-shipping") || strings.Contains(base, "-win32-shipping") || strings.Contains(base, "-wingdk-shipping"):
		f.Engine = "Unreal"
	case has("data.win"):
		f.Engine = "GameMaker"
	case has(stem + ".pck"):
		f.Engine = "Godot"
	case has("renpy") && has("lib"):
		f.Engine = "Ren'Py"
	case has("www") && (sub("www", "js", "rpg_core.js") || sub("www", "js", "rmmz_core.js")),
		has("js") && sub("js", "rmmz_core.js"):
		f.Engine = "RPG Maker MV/MZ"
	case has("rpg_rt.ldb") && has("rpg_rt.lmt"): // the exe may be renamed, or be EasyRPG Player
		f.Engine = "RPG Maker 2000/2003"
	case has("data.wolf") || exts[".wolf"] || sub("data", "basicdata"):
		f.Engine = "WOLF RPG Editor"
	case has("mkxp.conf") || strings.HasPrefix(stem, "mkxp"):
		f.Engine = "RPG Maker (mkxp)"
	case has("engine.dll") || sub("bin", "engine.dll"):
		f.Engine = "Source"
	case has("engine2.dll"):
		f.Engine = "Source 2"
	case has("crysystem.dll"):
		f.Engine = "CryEngine"
	case has("love.dll"):
		f.Engine = "LÖVE"
	case has("monogame.framework.dll") || has("fna.dll") || has("fna3d.dll") ||
		has("microsoft.xna.framework.dll") || has("microsoft.xna.framework.game.dll") || xnbContent(dir):
		f.Engine = "MonoGame / XNA"
	case has("pygame") || sub("_internal", "pygame") || sub("lib", "pygame"):
		f.Engine = "Pygame"
	case has("libhl.dll") || has("hlboot.dat"):
		f.Engine = "HashLink"
	case has("lime.ndll"):
		f.Engine = "OpenFL"
	case has("game.arcd") || has("game.dmanifest"):
		f.Engine = "Defold"
	case has("libcocos2d.dll"):
		f.Engine = "Cocos2d-x"
	case sub("meta-inf", "air", "application.xml"):
		f.Engine = "Adobe AIR"
	case exts[".xp3"]:
		f.Engine = "KiriKiri"
	case has("arc.nsa") || has("nscript.dat"):
		f.Engine = "NScripter"
	case has("scene.pck") && has("gameexe.dat"):
		f.Engine = "SiglusEngine"
	case exts[".ypf"]:
		f.Engine = "YU-RIS"
	case exts[".pfs"]:
		f.Engine = "Artemis"
	}
	for n := range names {
		switch {
		case strings.HasPrefix(n, "rgss") && strings.HasSuffix(n, ".dll"),
			strings.HasSuffix(n, ".rgssad"), strings.HasSuffix(n, ".rgss2a"), strings.HasSuffix(n, ".rgss3a"):
			if f.Engine == "" {
				f.Engine = "RPG Maker"
			}
		case storeRe.MatchString(n), middlewareRe.MatchString(n), wrapperRe.MatchString(n):
			f.Markers = append(f.Markers, n)
		case crackFileRe.MatchString(n):
			f.Markers = append(f.Markers, n)
			if id := readAppID(filepath.Join(dir, n)); id > 0 && f.SteamAppID == 0 {
				f.SteamAppID = id
			}
		}
	}
	// RPG Maker XP / VX / VX Ace with unpacked data: the RGSS DLL sits in
	// System\ and the exe's .ini names it.
	if f.Engine == "" && (iniMentions(filepath.Join(dir, stem+".ini"), "rgss") || iniMentions(filepath.Join(dir, "game.ini"), "rgss")) {
		f.Engine = "RPG Maker"
	}
	if has("steam_settings") {
		f.Markers = append(f.Markers, "steam_settings")
		if id := readAppID(filepath.Join(dir, "steam_settings", "steam_appid.txt")); id > 0 && f.SteamAppID == 0 {
			f.SteamAppID = id
		}
	}

	// Unreal: the exe lives in <Game>\<Project>\Binaries\Win64 (Unreal 4/5)
	// or <Game>\Binaries\Win64 (Unreal 3); the root has the Engine folder.
	lower := strings.ToLower(dir)
	if strings.HasSuffix(lower, `\binaries\win64`) || strings.HasSuffix(lower, `\binaries\win32`) || strings.HasSuffix(lower, `\binaries\wingdk`) {
		up2 := filepath.Dir(filepath.Dir(dir))
		root := filepath.Dir(up2)
		switch {
		case exists(filepath.Join(root, "Engine")):
			if f.Engine == "" {
				f.Engine = "Unreal"
			}
			f.RootDir = root
		case exists(filepath.Join(up2, "Engine")):
			if f.Engine == "" {
				f.Engine = "Unreal"
			}
			f.RootDir = up2
		default:
			f.RootDir = up2
		}
	} else if isGenericName(filepath.Base(dir)) {
		f.RootDir = filepath.Dir(dir)
	}

	// Electron / CEF / nw.js: a "web" app, not a game on its own, unless an
	// HTML5 game engine is packaged inside.
	asar := filepath.Join(dir, "resources", "app.asar")
	if exists(asar) || has("libcef.dll") ||
		(has("chrome_100_percent.pak") && has("resources.pak")) || has("nw.dll") {
		f.Electron = true
	}
	if f.Engine == "" {
		f.Engine = webGameEngine(dir, asar)
	}
	if f.Engine == "" && godotEmbedded(exePath) {
		f.Engine = "Godot"
	}
	f.APIs = gameAPIs(exeImports(exePath))
	f.ItchTitle, f.ItchDir = itchReceipt(dir)
	return f
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// readAppID reads a Steam app ID from steam_appid.txt (a bare number) or
// from a crack .ini ("AppId=1234", "RealAppId=1234").
func readAppID(path string) int {
	fh, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	for i := 0; sc.Scan() && i < 200; i++ {
		line := strings.TrimSpace(sc.Text())
		if n, err := strconv.Atoi(line); err == nil && n > 0 {
			return n
		}
		if m := appIDRe.FindStringSubmatch(line); m != nil {
			if n, err := strconv.Atoi(m[2]); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

// iniMentions reports whether the first 4 KB of a file contain a word
// (case-insensitive).
func iniMentions(path, word string) bool {
	fh, err := os.Open(path)
	if err != nil {
		return false
	}
	defer fh.Close()
	b := make([]byte, 4096)
	n, _ := io.ReadFull(fh, b)
	return bytes.Contains(bytes.ToLower(b[:n]), []byte(word))
}

// xnbContent reports whether the Content folder holds XNA / MonoGame assets
// (.xnb), at its top level or one folder down.
func xnbContent(dir string) bool {
	content := filepath.Join(dir, "Content")
	entries, err := os.ReadDir(content)
	if err != nil {
		return false
	}
	if len(entries) > 300 {
		entries = entries[:300]
	}
	subdirs := 0
	for _, e := range entries {
		if strings.EqualFold(filepath.Ext(e.Name()), ".xnb") {
			return true
		}
		if e.IsDir() && subdirs < 10 {
			subdirs++
			inner, _ := os.ReadDir(filepath.Join(content, e.Name()))
			for i, x := range inner {
				if i >= 300 {
					break
				}
				if strings.EqualFold(filepath.Ext(x.Name()), ".xnb") {
					return true
				}
			}
		}
	}
	return false
}

// godotEmbedded reports whether a Godot game's data is appended to its exe:
// the file then ends with the "GDPC" magic.
func godotEmbedded(exePath string) bool {
	fh, err := os.Open(exePath)
	if err != nil {
		return false
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil || st.Size() < 16 {
		return false
	}
	b := make([]byte, 4)
	if _, err := fh.ReadAt(b, st.Size()-4); err != nil {
		return false
	}
	return string(b) == "GDPC"
}

// webEngines are file names that HTML5 game engines put in their exports.
var webEngines = []struct{ needle, engine string }{
	{"c3runtime.js", "Construct 3"},
	{"c2runtime.js", "Construct 2"},
	{"runtimegame.js", "GDevelop"},
	{"rpg_core.js", "RPG Maker MV"},
	{"rmmz_core.js", "RPG Maker MZ"},
	{"tyrano", "TyranoBuilder"},
	{"phaser.min.js", "Phaser"},
	{"phaser.js", "Phaser"},
	{"cocos2d-js", "Cocos"},
}

func webEngineIn(s string) string {
	s = strings.ToLower(s)
	for _, w := range webEngines {
		if strings.Contains(s, w.needle) {
			return w.engine
		}
	}
	return ""
}

// webGameEngine recognises an HTML5 game packaged as an app: loose files,
// NW.js's package.nw (a zip) or Electron's app.asar.
func webGameEngine(dir, asar string) string {
	for _, d := range []string{dir, filepath.Join(dir, "www"), filepath.Join(dir, "scripts"), filepath.Join(dir, "www", "scripts")} {
		for _, n := range []string{"c3runtime.js", "c2runtime.js"} {
			if exists(filepath.Join(d, n)) {
				return webEngineIn(n)
			}
		}
	}
	if zr, err := zip.OpenReader(filepath.Join(dir, "package.nw")); err == nil {
		defer zr.Close()
		for i, f := range zr.File {
			if i >= 5000 {
				break
			}
			if e := webEngineIn(f.Name); e != "" {
				return e
			}
		}
	}
	return asarEngine(asar)
}

// asarEngine searches the file list of an Electron app.asar (a JSON header
// at the start of the archive, read in chunks, at most 4 MB).
func asarEngine(path string) string {
	fh, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer fh.Close()
	var head [16]byte
	if _, err := io.ReadFull(fh, head[:]); err != nil {
		return ""
	}
	size := int64(binary.LittleEndian.Uint32(head[12:])) // JSON length
	if size > 4<<20 {
		size = 4 << 20
	}
	buf := make([]byte, 64<<10)
	var tail string
	for read := int64(0); read < size; {
		n, err := fh.Read(buf[:min(int64(len(buf)), size-read)])
		if n > 0 {
			chunk := tail + string(buf[:n])
			if e := webEngineIn(chunk); e != "" {
				return e
			}
			if len(chunk) > 32 {
				tail = chunk[len(chunk)-32:]
			}
			read += int64(n)
		}
		if err != nil {
			break
		}
	}
	return ""
}

// itchReceipt reads the receipt the itch.io app leaves in a game's install
// folder (.itch\receipt.json.gz), in the exe's folder or up to 3 levels
// above. It returns the game's title and that folder, or "" when there is
// none or the item is not a game (tool, assets...).
func itchReceipt(dir string) (title, root string) {
	for i := 0; i < 4; i++ {
		fh, err := os.Open(filepath.Join(dir, ".itch", "receipt.json.gz"))
		if err == nil {
			defer fh.Close()
			zr, err := gzip.NewReader(fh)
			if err != nil {
				return "", ""
			}
			var r struct {
				Game struct {
					Title          string `json:"title"`
					Classification string `json:"classification"`
				} `json:"game"`
			}
			if json.NewDecoder(io.LimitReader(zr, 4<<20)).Decode(&r) != nil {
				return "", ""
			}
			if c := r.Game.Classification; c != "" && c != "game" {
				return "", ""
			}
			return strings.TrimSpace(r.Game.Title), dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return "", ""
}
