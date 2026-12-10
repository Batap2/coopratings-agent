package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Games that no library, Discord list nor GPU reveals: the engine gives them
// away (END ROLL, RPG Maker 2000, went unnoticed in 0.1.6).
func TestFingerprintEngines(t *testing.T) {
	root := t.TempDir()
	write := func(p string, b []byte) string {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, b, 0o644)
		return p
	}
	touch := func(parts ...string) string {
		return write(filepath.Join(append([]string{root}, parts...)...), []byte("x"))
	}

	cases := []struct {
		name, exe, engine, rootDir string
	}{}
	add := func(name, exe, engine, rootDir string) {
		cases = append(cases, struct{ name, exe, engine, rootDir string }{name, exe, engine, rootDir})
	}

	// RPG Maker 2000 in a generic "Data" folder: the name comes from the folder above.
	exe := touch("END ROLL", "Data", "RPG_RT.exe")
	touch("END ROLL", "Data", "RPG_RT.ldb")
	touch("END ROLL", "Data", "RPG_RT.lmt")
	add("RPG Maker 2000", exe, "RPG Maker 2000/2003", "END ROLL")

	// Same game run by EasyRPG Player dropped in its folder.
	exe = touch("Yume", "Player.exe")
	touch("Yume", "RPG_RT.ldb")
	touch("Yume", "RPG_RT.lmt")
	add("EasyRPG", exe, "RPG Maker 2000/2003", "Yume")

	exe = touch("Wolf", "Game.exe")
	touch("Wolf", "Data.wolf")
	add("WOLF RPG", exe, "WOLF RPG Editor", "Wolf")

	exe = touch("Wolf2", "Game.exe")
	touch("Wolf2", "Data", "BasicData", "Game.dat")
	add("WOLF RPG non empaqueté", exe, "WOLF RPG Editor", "Wolf2")

	// RPG Maker VX Ace with unpacked data: the DLL is in System\.
	exe = touch("Ace", "Game.exe")
	write(filepath.Join(root, "Ace", "Game.ini"), []byte("[Game]\r\nLibrary=System\\RGSS301.dll\r\nTitle=Ace\r\n"))
	touch("Ace", "System", "RGSS301.dll")
	add("VX Ace non chiffré", exe, "RPG Maker", "Ace")

	// Godot export with the data inside the exe.
	exe = write(filepath.Join(root, "Godot", "MonJeu.exe"), append(bytes.Repeat([]byte{0}, 64), []byte("\x00\x10\x00\x00\x00\x00\x00\x00GDPC")...))
	add("Godot PCK intégré", exe, "Godot", "Godot")

	exe = touch("Kiri", "game.exe")
	touch("Kiri", "data.xp3")
	add("KiriKiri", exe, "KiriKiri", "Kiri")

	exe = touch("Fna", "Celeste.exe")
	touch("Fna", "Content", "Graphics", "Atlases", "Gameplay.meta")
	touch("Fna", "Content", "Dialog", "English.xnb")
	add("XNA (Content\\*.xnb)", exe, "MonoGame / XNA", "Fna")

	// Construct 2 exported with NW.js: the runtime is inside package.nw.
	exe = touch("C2", "game.exe")
	touch("C2", "nw.dll")
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for _, n := range []string{"index.html", "c2runtime.js", "package.json"} {
		w, _ := zw.Create(n)
		w.Write([]byte("x"))
	}
	zw.Close()
	write(filepath.Join(root, "C2", "package.nw"), zbuf.Bytes())
	add("Construct 2 (NW.js)", exe, "Construct 2", "C2")

	// GDevelop exported with Electron: the runtime is listed in app.asar.
	exe = touch("GD", "Mon Jeu.exe")
	write(filepath.Join(root, "GD", "resources", "app.asar"), makeAsar(`{"files":{"index.html":{"size":1,"offset":"0"},"runtimegame.js":{"size":1,"offset":"1"}}}`))
	add("GDevelop (Electron)", exe, "GDevelop", "GD")

	for _, c := range cases {
		f := computeFingerprint(c.exe)
		if f.Engine != c.engine || !f.isGame() {
			t.Errorf("%s : moteur %q, attendu %q (%+v)", c.name, f.Engine, c.engine, f)
		}
		if got := gameFolderName(f.RootDir); got != c.rootDir {
			t.Errorf("%s : dossier du jeu %q, attendu %q", c.name, got, c.rootDir)
		}
	}

	// ReShade / dgVoodoo next to an old game: a copy of a Windows DLL.
	exe = touch("Vieux", "vieux.exe")
	touch("Vieux", "d3d9.dll")
	touch("Vieux", "ReShade.ini")
	if f := computeFingerprint(exe); !slices.Contains(f.Markers, "d3d9.dll") || !slices.Contains(f.Markers, "reshade.ini") {
		t.Errorf("wrapper : %+v", f)
	}

	// An Electron app without a game engine stays a non-game.
	exe = touch("Chat", "chat.exe")
	write(filepath.Join(root, "Chat", "resources", "app.asar"), makeAsar(`{"files":{"main.js":{},"preload.js":{}}}`))
	if f := computeFingerprint(exe); !f.Electron || f.isGame() {
		t.Errorf("Electron ordinaire : %+v", f)
	}
}

func TestItchReceipt(t *testing.T) {
	root := t.TempDir()
	receipt := func(dir, json string) {
		os.MkdirAll(filepath.Join(dir, ".itch"), 0o755)
		var b bytes.Buffer
		zw := gzip.NewWriter(&b)
		zw.Write([]byte(json))
		zw.Close()
		os.WriteFile(filepath.Join(dir, ".itch", "receipt.json.gz"), b.Bytes(), 0o644)
	}
	game := filepath.Join(root, "apps", "my-little-game")
	receipt(game, `{"game":{"id":1,"title":"My Little Game","classification":"game"},"files":["bin/game.exe"]}`)
	os.MkdirAll(filepath.Join(game, "bin"), 0o755)
	os.WriteFile(filepath.Join(game, "bin", "game.exe"), []byte("x"), 0o644)
	f := computeFingerprint(filepath.Join(game, "bin", "game.exe"))
	if f.ItchTitle != "My Little Game" || f.ItchDir != game {
		t.Errorf("itch : %q %q", f.ItchTitle, f.ItchDir)
	}
	tool := filepath.Join(root, "apps", "pixel-tool")
	receipt(tool, `{"game":{"id":2,"title":"Pixel Tool","classification":"tool"}}`)
	if title, _ := itchReceipt(tool); title != "" {
		t.Errorf("un outil itch.io n'est pas un jeu : %q", title)
	}
}

func TestGameAPIs(t *testing.T) {
	cases := []struct {
		imports []string
		want    []string
	}{
		{[]string{"kernel32.dll", "user32.dll", "ddraw.dll", "winmm.dll"}, []string{"ddraw.dll"}},
		{[]string{"kernel32.dll", "d3d8.dll", "dinput8.dll"}, []string{"d3d8.dll"}},
		{[]string{"xinput1_4.dll", "kernel32.dll"}, nil}, // ASUS Update
		{[]string{"xinput1_4.dll", "d3d11.dll"}, []string{"xinput1_4.dll", "d3d11.dll"}},
		{[]string{"steam_api64.dll"}, []string{"steam_api64.dll"}},
		// Ordinary software: Direct3D 11 / DXGI / OpenGL alone, or a racing wheel tool's DirectInput.
		{[]string{"d3d11.dll", "dxgi.dll", "opengl32.dll", "hid.dll"}, nil},
		{[]string{"dinput8.dll", "setupapi.dll"}, nil},
		// Blender: OpenAL (and SDL) are general multimedia libraries.
		{[]string{"openal32.dll", "dxgi.dll", "python313.dll"}, nil},
		{[]string{"sdl2.dll", "opengl32.dll"}, nil},
		// DirectInput + Direct3D 11: a game (Assetto Corsa EVO).
		{[]string{"dinput8.dll", "d3d11.dll", "dxgi.dll"}, []string{"dinput8.dll", "d3d11.dll", "dxgi.dll"}},
	}
	for _, c := range cases {
		got := gameAPIs(c.imports)
		slices.Sort(got)
		want := slices.Clone(c.want)
		slices.Sort(want)
		want = slices.Compact(want)
		if !slices.Equal(got, want) {
			t.Errorf("gameAPIs(%v) = %v, attendu %v", c.imports, got, want)
		}
	}
}

// The import table reader agrees with Go's debug/pe on real Windows exes
// (it also reads delay-loaded DLLs, which debug/pe skips).
func TestExeImports(t *testing.T) {
	self, _ := os.Executable()
	exes := []string{self}
	for _, n := range []string{"notepad.exe", "cmd.exe", "taskmgr.exe", "dxdiag.exe"} {
		exes = append(exes, filepath.Join(os.Getenv("WINDIR"), "System32", n))
	}
	checked := 0
	for _, p := range exes {
		f, err := pe.Open(p)
		if err != nil {
			continue
		}
		syms, _ := f.ImportedSymbols()
		f.Close()
		want := map[string]bool{}
		for _, s := range syms {
			if i := strings.LastIndex(s, ":"); i >= 0 {
				want[strings.ToLower(s[i+1:])] = true
			}
		}
		got := exeImports(p)
		for w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("%s : %s manquant dans %v", filepath.Base(p), w, got)
			}
		}
		checked++
	}
	if checked == 0 {
		t.Skip("aucun exe lisible")
	}
	if exeImports(filepath.Join(t.TempDir(), "absent.exe")) != nil {
		t.Error("fichier absent : nil attendu")
	}
}

func TestStreakLatch(t *testing.T) {
	d := &detector{gpuStreak: map[string]int{}, fsStreak: map[string]int{}, latched: map[uint32]latch{}}
	const key = `c:\jeux\endroll\rpg_rt.exe`
	for i := 0; i < gpuStreakNeeded-1; i++ {
		if s := d.streakSignal(key, 42, 0, true, false); s != "" {
			t.Fatalf("signal trop tôt (passage %d) : %q", i, s)
		}
	}
	if s := d.streakSignal(key, 42, 0, true, false); s != "plein écran au premier plan" {
		t.Fatalf("plein écran : %q", s)
	}
	// Alt-tab or loading screen: same process, the signal stays.
	if s := d.streakSignal(key, 42, 0, false, false); s != "plein écran au premier plan" {
		t.Errorf("signal perdu à l'alt-tab : %q", s)
	}
	// Relaunched (new PID): start again.
	if s := d.streakSignal(key, 43, 0, false, false); s != "" {
		t.Errorf("nouveau processus : %q", s)
	}
	// Electron apps never get it.
	for i := 0; i < gpuStreakNeeded; i++ {
		if s := d.streakSignal(`c:\app\app.exe`, 7, 50, false, true); s != "" {
			t.Errorf("Electron : %q", s)
		}
	}
}

func TestEngineNamesAreGeneric(t *testing.T) {
	for _, n := range []string{"RPG Maker 2000", "RPG Maker VX Ace", "EasyRPG Player", "Data", "Player", "Java(TM) Platform SE binary", "nw.js", "LÖVE"} {
		if names := addName(nil, n); len(names) != 0 {
			t.Errorf("%q devrait être ignoré, obtenu %v", n, names)
		}
	}
}

// makeAsar builds an Electron archive holding only its JSON file list.
func makeAsar(header string) []byte {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[0:], 4)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(header)+8))
	binary.LittleEndian.PutUint32(b[8:], uint32(len(header)+4))
	binary.LittleEndian.PutUint32(b[12:], uint32(len(header)))
	return append(b, header...)
}
