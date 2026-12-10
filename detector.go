package main

// Detection: which of the open programs are games?
//
//  1. Only processes with a visible window are considered, excluding the
//     Windows folder and known software (browsers, Discord, OBS...).
//  2. A program is a candidate if it has at least one signal:
//       - it is installed in a game library (Steam, Epic, GOG, itch.io...);
//       - it is an emulator with a game loaded;
//       - a game fingerprint sits next to its exe (engine, store, crack,
//         wrapper) or its exe imports a game API (DirectDraw, Direct3D 9...);
//       - it is in the known-games list (Discord) or in Windows' own list
//         of games (Game Bar);
//       - it keeps the GPU's 3D engine busy, or stays fullscreen in the
//         foreground, for several minutes in a row (not counted for
//         Electron / CEF web apps). Once reached, this signal lasts as long
//         as the process runs: a loading screen or an alt-tab does not end
//         the session.
//  3. The server then confirms that it is a game, and which one (agent.go).
//
// No signal means the program is ignored silently.

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	gpuGameThreshold = 10.0 // % of the 3D engine, averaged over one scan
	gpuStreakNeeded  = 3    // consecutive scans (~3 min) required for the GPU-only and fullscreen signals
)

// excludedExe lists software that is never a game (lowercase exe name).
var excludedExe = map[string]bool{}

func init() {
	for _, n := range strings.Split(`chrome, msedge, firefox, brave, opera, opera_gx, vivaldi, iexplore, arc, librewolf, waterfox, thorium,
discord, discordptb, discordcanary, slack, teams, ms-teams, zoom, skype, telegram, whatsapp, signal, element,
steam, steamwebhelper, steamservice, epicgameslauncher, epicwebhelper, galaxyclient, goggalaxy,
battle.net, eadesktop, eabackgroundservice, origin, ubisoftconnect, upc, uplay, xboxpcapp, gamebar,
playnite.desktopapp, playnite.fullscreenapp, heroic, itch, amazon games, riotclientux, riotclientservices, leagueclientux,
vrmonitor, vrserver, vrcompositor, vrdashboard, steamvr_room_setup,
vlc, mpc-hc, mpc-hc64, mpc-be64, potplayermini, potplayermini64, spotify, wmplayer, music.ui, video.ui,
code, devenv, rider64, idea64, pycharm64, goland64, webstorm64, clion64, studio64, sublime_text, notepad, notepad++,
windowsterminal, wt, powershell, pwsh, cmd, conhost,
blender, unity, unity hub, unityhub, unrealeditor, ue4editor, godot, photoshop, illustrator, afterfx,
adobe premiere pro, resolve, obs64, obs32, streamlabs, gimp-2.10, krita, inkscape, paintdotnet, aseprite,
cinema 4d, 3dsmax, maya, substancepainter, houdini, clipstudiopaint, lightroom, audacity, fl64, reaper, ableton live 12 suite,
winword, excel, powerpnt, outlook, onenote, acrord32, acrobat, sumatrapdf,
explorer, taskmgr, systemsettings, applicationframehost, textinputhost, searchhost, shellexperiencehost,
startmenuexperiencehost, lockapp, mmc, regedit, control,
wallpaper32, wallpaper64, webwallpaper32, livelywpf, lively, rainmeter, soundpad, voicemeeter, voicemeeterpro,
msiafterburner, rtss, nvidia app, nvcontainer, nvidia overlay, amdrsserv, radeonsoftware,
lghub, icue, steelseriesgg, razer synapse, 7zfm, winrar, qbittorrent, utorrent,
obsidian, notion, figma, postman, insomnia, filezilla, putty, winscp, anydesk, teamviewer, parsecd,
t3 code (beta), t3 code, claude, chatgpt, cursor,
mpv, mpvnet, mpc-qt, smplayer, kmplayer, kmplayer64x, gom, kodi, plex, plex htpc, plexamp, jellyfinmediaplayer,
jellyfin media player, stremio, photos, microsoft.photos, imageglass, i_view32, i_view64, honeyview, nomacs, xnviewmp,
scrcpy, ffplay, moonlight, rustdesk, geforcenow, shadow, vmware, vmplayer, virtualbox, virtualboxvm,
launchbox, bigbox, emulationstation, es-de, pegasus-fe, retrobat,
ds4windows, dsx, x360ce, joytokey, antimicrox, rewasd`, ",") {
		if n = strings.TrimSpace(n); n != "" {
			excludedExe[n+".exe"] = true
		}
	}
}

type candidate struct {
	Key        string // detection identity: exe path, or emu:<platforms>:<game>
	PID        uint32
	Path       string
	Started    time.Time
	Source     string   // steam, epic, gog, xbox, ubisoft, itch, emulateur, empreinte, discord, windows, gpu, plein-ecran
	Signals    []string // for the diagnostic report
	SteamAppID int
	Names      []string
	Platforms  []string
	GPU        float64
}

// procReport is what the detector concluded about a program (diagnostic).
type procReport struct {
	Path     string
	Titles   []string
	GPU      float64
	Decision string
	Signals  []string
}

type detector struct {
	libs      libraries
	winGames  windowsGames
	disc      *detectableList
	gpu       *gpuSampler
	gpuStreak map[string]int
	fsStreak  map[string]int
	latched   map[uint32]latch // processes that reached a GPU / fullscreen streak
	self      string
	windir    string
}

// latch keeps a streak signal for the rest of a process's life (key: its
// exe, in case Windows reuses the PID for another program).
type latch struct {
	key    string
	signal string
}

func newDetector() *detector {
	return &detector{
		disc:      loadDetectable(),
		gpu:       newGPUSampler(),
		gpuStreak: map[string]int{},
		fsStreak:  map[string]int{},
		latched:   map[uint32]latch{},
		self:      strings.ToLower(currentExe()),
		windir:    strings.ToLower(filepath.Clean(os.Getenv("WINDIR"))) + `\`,
	}
}

// streakSignal counts the scans in a row with sustained 3D or a foreground
// fullscreen window. At gpuStreakNeeded, the signal is latched to the
// process: a loading screen or an alt-tab no longer ends the session.
func (d *detector) streakSignal(key string, pid uint32, gpu float64, fullscreen, electron bool) string {
	bump := func(m map[string]int, on bool) {
		if on {
			m[key]++
		} else {
			m[key] = 0
		}
	}
	bump(d.gpuStreak, gpu >= gpuGameThreshold)
	bump(d.fsStreak, fullscreen)
	if l, ok := d.latched[pid]; ok && l.key == key {
		return l.signal
	}
	if electron {
		return ""
	}
	s := ""
	switch {
	case d.gpuStreak[key] >= gpuStreakNeeded:
		s = "carte graphique 3D soutenue"
	case d.fsStreak[key] >= gpuStreakNeeded:
		s = "plein écran au premier plan"
	default:
		return ""
	}
	d.latched[pid] = latch{key: key, signal: s}
	return s
}

func (d *detector) scan() ([]candidate, []procReport) {
	d.libs.refresh()
	d.winGames.refresh()
	gpu := d.gpu.sample()
	running := steamRunningAppID()
	procs := listWindowedProcesses()

	var cands []candidate
	var reports []procReport
	seenStreak := map[string]bool{}
	for pid, p := range procs {
		lower := strings.ToLower(p.Path)
		base := filepath.Base(lower)
		rep := procReport{Path: p.Path, Titles: p.Titles, GPU: gpu[pid]}
		switch {
		case lower == d.self:
			continue
		case strings.HasPrefix(lower, d.windir):
			rep.Decision = "ignoré (Windows)"
			reports = append(reports, rep)
			continue
		case excludedExe[base]:
			rep.Decision = "ignoré (logiciel connu)"
			reports = append(reports, rep)
			continue
		}

		// Emulators only count with a game loaded.
		if e := findEmulator(p.Path); e != nil {
			title := emulatorGameTitle(e, p.Titles)
			if title == "" {
				rep.Decision = "émulateur sans jeu chargé"
				reports = append(reports, rep)
				continue
			}
			c := candidate{
				Key:       "emu:" + strings.Join(e.platforms, ",") + ":" + strings.ToLower(title),
				PID:       pid,
				Path:      p.Path,
				Started:   p.Started,
				Source:    "emulateur",
				Signals:   []string{"émulateur " + e.name},
				Names:     []string{title},
				Platforms: e.platforms,
				GPU:       gpu[pid],
			}
			rep.Decision, rep.Signals = "JEU « "+title+" »", c.Signals
			reports = append(reports, rep)
			cands = append(cands, c)
			continue
		}

		lib := d.libs.match(p.Path)
		fp := inspectExe(p.Path)
		discName, withFolder := d.disc.match(p.Path)
		discOK := discName != "" && (withFolder || gpu[pid] >= 2)
		winGame := d.winGames.has(p.Path)
		seenStreak[lower] = true
		streak := d.streakSignal(lower, pid, gpu[pid], p.Fullscreen, fp.Electron)
		// A game installed a moment ago is not in the library list yet.
		if lib == nil && (fp.isGame() || discOK || winGame || streak != "") && d.libs.reloadIfOlder(p.Started) {
			lib = d.libs.match(p.Path)
		}
		// Installed by the itch.io app: its receipt gives the exact title.
		if lib == nil && fp.ItchTitle != "" {
			lib = &libraryGame{Launcher: "itch", Dir: normDir(fp.ItchDir), Name: fp.ItchTitle}
		}
		var signals []string
		source := ""
		if lib != nil {
			signals = append(signals, "bibliothèque "+lib.Launcher)
			source = lib.Launcher
			if lib.SteamAppID > 0 && lib.SteamAppID == running {
				signals = append(signals, "Steam : en cours")
			}
		}
		if fp.Engine != "" || len(fp.Markers) > 0 {
			s := "empreinte"
			if fp.Engine != "" {
				s += " " + fp.Engine
			}
			if len(fp.Markers) > 0 {
				s += " (" + strings.Join(fp.Markers, ", ") + ")"
			}
			signals = append(signals, s)
		}
		if len(fp.APIs) > 0 {
			signals = append(signals, "API de jeu : "+strings.Join(fp.APIs, ", "))
		}
		if fp.isGame() && source == "" {
			source = "empreinte"
		}
		if discOK {
			signals = append(signals, "liste Discord : "+discName)
			if source == "" {
				source = "discord"
			}
		}
		if winGame {
			signals = append(signals, "jeu reconnu par Windows (Game Bar)")
			if source == "" {
				source = "windows"
			}
		}
		if len(signals) == 0 && streak != "" {
			signals = append(signals, streak)
			source = "gpu"
			if strings.HasPrefix(streak, "plein écran") {
				source = "plein-ecran"
			}
		}
		rep.Signals = signals
		if len(signals) == 0 {
			rep.Decision = "pas un jeu"
			switch {
			case d.gpuStreak[lower] > 0:
				rep.Decision = "à surveiller (3D depuis " + itoa(d.gpuStreak[lower]) + " min)"
			case d.fsStreak[lower] > 0:
				rep.Decision = "à surveiller (plein écran depuis " + itoa(d.fsStreak[lower]) + " min)"
			}
			reports = append(reports, rep)
			continue
		}

		c := candidate{
			Key:     lower,
			PID:     pid,
			Path:    p.Path,
			Started: p.Started,
			Source:  source,
			Signals: signals,
			GPU:     gpu[pid],
		}
		if lib != nil {
			c.SteamAppID = lib.SteamAppID
			c.Names = addName(c.Names, lib.Name)
		}
		if c.SteamAppID == 0 {
			c.SteamAppID = fp.SteamAppID
		}
		if discName != "" {
			c.Names = addName(c.Names, discName)
		}
		c.Names = addName(c.Names, exeProductName(p.Path))
		c.Names = addName(c.Names, gameFolderName(fp.RootDir))
		c.Names = addName(c.Names, filepath.Base(p.Path))
		if len(p.Titles) > 0 {
			c.Names = addName(c.Names, p.Titles[0])
		}
		rep.Decision = "JEU"
		if len(c.Names) > 0 {
			rep.Decision += " « " + c.Names[0] + " »"
		}
		reports = append(reports, rep)
		cands = append(cands, c)
	}
	for k := range d.gpuStreak {
		if !seenStreak[k] {
			delete(d.gpuStreak, k)
			delete(d.fsStreak, k)
		}
	}
	for pid := range d.latched {
		if procs[pid] == nil {
			delete(d.latched, pid)
		}
	}
	return cands, reports
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
