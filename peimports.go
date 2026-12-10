package main

// Game APIs: the DLLs an exe imports, read from the file on disk (its import
// tables), never from the running process: nothing is opened in the game, so
// there is no risk with anti-cheat software.
//
// A program that imports DirectDraw, Direct3D 8/9 or XAudio is a game,
// whatever its engine: no installed software imports them (checked on ~1,100
// exes of ordinary software), while old 2D games, GameMaker 8 games or
// home-made engines use nothing else. Direct3D 11/12, DXGI, OpenGL and Vulkan
// are imported by ordinary software too (DaVinci Resolve, Blender,
// qBittorrent...), and DirectInput, DirectSound or XInput by peripheral tools
// and updaters (racing wheels, ASUS Update): those only count together,
// input or sound plus graphics. SDL and OpenAL never count: Blender imports
// OpenAL and Direct3D 11 (checked again without the excludedExe list).

import (
	"encoding/binary"
	"os"
	"strings"
)

// gameAPIs returns the imported DLLs that give the exe away as a game.
func gameAPIs(imports []string) []string {
	var strong, input, graphics []string
	for _, n := range imports {
		switch {
		case n == "ddraw.dll", n == "d3d8.dll", n == "d3d9.dll", strings.HasPrefix(n, "xaudio2"),
			strings.HasPrefix(n, "x3daudio"), strings.HasPrefix(n, "xapofx"),
			strings.HasPrefix(n, "d3dx"), storeRe.MatchString(n), middlewareRe.MatchString(n) && !strings.HasPrefix(n, "xinput"):
			strong = append(strong, n)
		case n == "dinput.dll", n == "dinput8.dll", n == "dsound.dll", strings.HasPrefix(n, "xinput"):
			input = append(input, n)
		case strings.HasPrefix(n, "d3d1"), n == "dxgi.dll", n == "opengl32.dll", n == "vulkan-1.dll":
			graphics = append(graphics, n)
		}
	}
	if len(input) > 0 && len(graphics) > 0 {
		strong = append(strong, input...)
		strong = append(strong, graphics...)
	}
	return strong
}

// exeImports returns the lowercase names of the DLLs an exe imports, normal
// and delay-loaded. Only the headers and the import tables are read (a few
// KB), not the whole file. nil if it is not a readable PE file.
func exeImports(path string) []string {
	fh, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer fh.Close()
	r := peReader{f: fh}

	if r.u16(0) != 0x5A4D { // "MZ"
		return nil
	}
	pe := int64(r.u32(0x3C))
	if pe <= 0 || r.u32(pe) != 0x00004550 { // "PE\0\0"
		return nil
	}
	nSections := int64(r.u16(pe + 6))
	optSize := int64(r.u16(pe + 20))
	opt := pe + 24
	var dirs, nDirs int64
	var imageBase uint64
	switch r.u16(opt) {
	case 0x10B: // PE32
		imageBase = uint64(r.u32(opt + 28))
		nDirs, dirs = int64(r.u32(opt+92)), opt+96
	case 0x20B: // PE32+
		imageBase = r.u64(opt + 24)
		nDirs, dirs = int64(r.u32(opt+108)), opt+112
	default:
		return nil
	}
	if r.err != nil || nSections > 96 {
		return nil
	}
	for i := int64(0); i < nSections; i++ {
		s := opt + optSize + i*40
		r.sections = append(r.sections, peSection{
			va: r.u32(s + 12), vsize: r.u32(s + 8), rawSize: r.u32(s + 16), raw: r.u32(s + 20),
		})
	}

	var out []string
	seen := map[string]bool{}
	add := func(rva uint32) {
		if n := strings.ToLower(r.cstring(rva)); n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	// Import directory (entry 1): 20-byte descriptors, name RVA at +12.
	if nDirs > 1 {
		if off, ok := r.rvaToOff(r.u32(dirs + 8)); ok {
			for i := int64(0); i < 512; i++ {
				name := r.u32(off + i*20 + 12)
				if name == 0 || r.err != nil {
					break
				}
				add(name)
			}
		}
	}
	// Delay-load directory (entry 13): 32-byte descriptors, name at +4. Old
	// linkers (attribute bit 0 clear) store a virtual address, not an RVA.
	if nDirs > 13 {
		if off, ok := r.rvaToOff(r.u32(dirs + 13*8)); ok {
			for i := int64(0); i < 512; i++ {
				d := off + i*32
				name := r.u32(d + 4)
				if name == 0 || r.err != nil {
					break
				}
				if r.u32(d)&1 == 0 && uint64(name) > imageBase {
					name = uint32(uint64(name) - imageBase)
				}
				add(name)
			}
		}
	}
	return out
}

type peSection struct{ va, vsize, rawSize, raw uint32 }

type peReader struct {
	f        *os.File
	sections []peSection
	err      error
}

func (r *peReader) read(off int64, n int) []byte {
	b := make([]byte, n)
	if r.err == nil && off >= 0 {
		_, r.err = r.f.ReadAt(b, off)
	}
	return b
}

func (r *peReader) u16(off int64) uint16 { return binary.LittleEndian.Uint16(r.read(off, 2)) }
func (r *peReader) u32(off int64) uint32 { return binary.LittleEndian.Uint32(r.read(off, 4)) }
func (r *peReader) u64(off int64) uint64 { return binary.LittleEndian.Uint64(r.read(off, 8)) }

func (r *peReader) rvaToOff(rva uint32) (int64, bool) {
	if rva == 0 {
		return 0, false
	}
	for _, s := range r.sections {
		size := s.vsize
		if s.rawSize > size {
			size = s.rawSize
		}
		if rva >= s.va && rva < s.va+size {
			return int64(rva-s.va) + int64(s.raw), true
		}
	}
	return 0, false
}

// cstring reads a DLL name (ASCII, at most 128 bytes) at an RVA.
func (r *peReader) cstring(rva uint32) string {
	off, ok := r.rvaToOff(rva)
	if !ok || r.err != nil {
		return ""
	}
	b := make([]byte, 128)
	n, _ := r.f.ReadAt(b, off)
	b = b[:n]
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	} else {
		return ""
	}
	for _, c := range b {
		if c < 0x20 || c > 0x7E {
			return ""
		}
	}
	return string(b)
}
