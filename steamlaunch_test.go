package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestSteamRelPath(t *testing.T) {
	cases := map[string]string{
		`C:\Program Files (x86)\Steam\steamapps\common\To the Moon\Minisode_2 (SerenityForge)\To the Moon - Sigmund Minisode 2.exe`: `minisode_2 (serenityforge)\to the moon - sigmund minisode 2.exe`,
		`D:\SteamLibrary\steamapps\common\Peak\PEAK.exe`: `peak.exe`,
		`D:\SteamLibrary\steamapps\common\Peak`:          ``,
		`C:\Games\Hades\Hades.exe`:                       ``,
	}
	for in, want := range cases {
		if got := steamRelPath(in); got != want {
			t.Errorf("%s : %q, attendu %q", in, got, want)
		}
	}
}

// Launch options as Steam lists them (appinfo.vdf of a real PC, 2026-12).
func TestLaunchDLC(t *testing.T) {
	toTheMoon := []steamLaunch{
		{Exe: "ToTheMoon.app/Contents/MacOS/steamshim_parent", OSList: "macos"},
		{Exe: "Sigmund Holiday Special 2/launch_linux.sh", Type: "option2", OSList: "linux", DLC: []int{339550}},
		{Exe: `To the Moon (SerenityForge)\To the Moon.exe`, OSList: "windows"},
		{Exe: `Minisode_1 (SerenityForge)\To the Moon - Sigmund Minisode 1.exe`, OSList: "windows", DLC: []int{338250}},
		{Exe: `Minisode_2 (SerenityForge)\To the Moon - Sigmund Minisode 2.exe`, OSList: "windows", DLC: []int{339550}},
		{Exe: `To the Moon\To the Moon.exe`, OSList: "windows"},
		{Exe: `Minisode_2\Sigmund Holiday Special 2\SigCorp Minisode 2.exe`, OSList: "windows", DLC: []int{339550}},
	}
	farCry5 := []steamLaunch{ // the game's exe needs a licence DLC
		{Exe: `bin\FarCry5.exe`, Type: "default", DLC: []int{1716580}},
		{Exe: `bin\ArcadeEditor64.exe`, Type: "editor", DLC: []int{1716580}},
		{Exe: `bin\FarCry5.exe`, Type: "none", DLC: []int{1716581}},
	}
	payday2 := []steamLaunch{
		{Exe: "payday2_win32_release.exe", Type: "default"},
		{Exe: "payday2_win32_release_vr.exe", Type: "vr", DLC: []int{826090}},
	}
	prey := []steamLaunch{ // Mooncrash: the game's exe with other arguments
		{Exe: `Binaries\Danielle\x64\Release\Prey.exe`, Type: "default"},
		{Exe: `Binaries\Danielle\x64\Release\Prey.exe`, Type: "option1", DLC: []int{865670}},
	}
	xcom2 := []steamLaunch{
		{Exe: `Binaries\Win64\XCom2.exe`},
		{Exe: `\XCom2-WarOfTheChosen\Binaries\Win64\XCom2.exe`, Type: "option3", DLC: []int{593380}},
	}
	for _, tc := range []struct {
		name   string
		launch []steamLaunch
		rel    string
		want   int
	}{
		{"To the Moon", toTheMoon, `to the moon (serenityforge)\to the moon.exe`, 0},
		{"To the Moon Classic", toTheMoon, `to the moon\to the moon.exe`, 0},
		{"Minisode 1", toTheMoon, `minisode_1 (serenityforge)\to the moon - sigmund minisode 1.exe`, 338250},
		{"Minisode 2 Classic", toTheMoon, `minisode_2\sigmund holiday special 2\sigcorp minisode 2.exe`, 339550},
		{"exe absent des options", toTheMoon, `to the moon (serenityforge)\unitycrashhandler64.exe`, 0},
		{"Far Cry 5 (licences)", farCry5, `bin\farcry5.exe`, 0},
		{"Far Cry 5 éditeur", farCry5, `bin\arcadeeditor64.exe`, 0},
		{"Payday 2 VR", payday2, `payday2_win32_release_vr.exe`, 0},
		{"Prey Mooncrash", prey, `binaries\danielle\x64\release\prey.exe`, 0},
		{"XCOM 2 War of the Chosen", xcom2, `xcom2-warofthechosen\binaries\win64\xcom2.exe`, 593380},
	} {
		if got := launchDLC(tc.launch, tc.rel); got != tc.want {
			t.Errorf("%s : %d, attendu %d", tc.name, got, tc.want)
		}
	}
}

// kvWriter writes Valve binary key-values (v29: keys in a table).
type kvWriter struct {
	buf  bytes.Buffer
	v29  bool
	keys []string
	idx  map[string]int
}

func (w *kvWriter) key(k string) {
	if !w.v29 {
		w.buf.WriteString(k)
		w.buf.WriteByte(0)
		return
	}
	i, ok := w.idx[k]
	if !ok {
		i = len(w.keys)
		w.keys = append(w.keys, k)
		w.idx[k] = i
	}
	binary.Write(&w.buf, binary.LittleEndian, int32(i))
}

func (w *kvWriter) write(m kvMap) {
	for k, v := range m {
		switch v := v.(type) {
		case kvMap:
			w.buf.WriteByte(0x00)
			w.key(k)
			w.write(v)
		case string:
			w.buf.WriteByte(0x01)
			w.key(k)
			w.buf.WriteString(v)
			w.buf.WriteByte(0)
		case int:
			w.buf.WriteByte(0x02)
			w.key(k)
			binary.Write(&w.buf, binary.LittleEndian, int32(v))
		}
	}
	w.buf.WriteByte(0x08)
}

// writeAppinfo writes an appinfo.vdf holding these apps.
func writeAppinfo(t *testing.T, v29 bool, apps map[int]kvMap) string {
	t.Helper()
	w := &kvWriter{v29: v29, idx: map[string]int{}}
	var entries bytes.Buffer
	for id, kv := range apps {
		w.buf.Reset()
		w.write(kv)
		body := append(make([]byte, 60), w.buf.Bytes()...)
		binary.Write(&entries, binary.LittleEndian, uint32(id))
		binary.Write(&entries, binary.LittleEndian, uint32(len(body)))
		entries.Write(body)
	}
	binary.Write(&entries, binary.LittleEndian, uint32(0))
	var f bytes.Buffer
	if v29 {
		binary.Write(&f, binary.LittleEndian, uint32(appinfoV29))
		binary.Write(&f, binary.LittleEndian, uint32(1))
		binary.Write(&f, binary.LittleEndian, int64(16+entries.Len()))
		f.Write(entries.Bytes())
		binary.Write(&f, binary.LittleEndian, uint32(len(w.keys)))
		for _, k := range w.keys {
			f.WriteString(k)
			f.WriteByte(0)
		}
	} else {
		binary.Write(&f, binary.LittleEndian, uint32(appinfoV28))
		binary.Write(&f, binary.LittleEndian, uint32(1))
		f.Write(entries.Bytes())
	}
	path := filepath.Join(t.TempDir(), "appinfo.vdf")
	if err := os.WriteFile(path, f.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadSteamLaunch(t *testing.T) {
	apps := map[int]kvMap{
		400: {"appinfo": kvMap{"common": kvMap{"name": "Portal"}}},
		206440: {"appinfo": kvMap{"config": kvMap{"launch": kvMap{
			"11": kvMap{"executable": `To the Moon (SerenityForge)\To the Moon.exe`, "config": kvMap{"oslist": "windows"}},
			"13": kvMap{"executable": `Minisode_2 (SerenityForge)\To the Moon - Sigmund Minisode 2.exe`,
				"config": kvMap{"oslist": "windows", "ownsdlc": "339550"}},
			"8": kvMap{"executable": "Sigmund Holiday Special 2/launch_linux.sh", "type": "option2",
				"config": kvMap{"oslist": "linux", "ownsdlc": 339550}},
		}}}},
	}
	for _, v29 := range []bool{true, false} {
		path := writeAppinfo(t, v29, apps)
		launch, err := readSteamLaunch(path, 206440)
		if err != nil || len(launch) != 3 {
			t.Fatalf("v29=%v : %+v, %v", v29, launch, err)
		}
		if got := launchDLC(launch, `minisode_2 (serenityforge)\to the moon - sigmund minisode 2.exe`); got != 339550 {
			t.Errorf("v29=%v : Minisode 2 → %d, attendu 339550", v29, got)
		}
		if got := launchDLC(launch, `to the moon (serenityforge)\to the moon.exe`); got != 0 {
			t.Errorf("v29=%v : To the Moon → %d, attendu 0", v29, got)
		}
		if _, err := readSteamLaunch(path, 12345); err == nil {
			t.Errorf("v29=%v : jeu absent sans erreur", v29)
		}
	}
	bad := filepath.Join(t.TempDir(), "appinfo.vdf")
	os.WriteFile(bad, []byte("pas un appinfo"), 0o644)
	if _, err := readSteamLaunch(bad, 206440); err == nil {
		t.Error("fichier invalide lu sans erreur")
	}
}
