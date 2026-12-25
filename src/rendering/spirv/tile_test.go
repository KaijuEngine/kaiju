// Copyright (c) 2015-present Brent Farris. MIT License.
package spirv

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

func TestTileReader(t *testing.T) {
	prefix := os.Getenv("KAIJU_GI_TILE_MODULES")
	if prefix == "" {
		t.Skip("set KAIJU_GI_TILE_MODULES to the cooked pair's path prefix")
	}
	read := func(stage string) []byte {
		b, err := os.ReadFile(prefix + stage + ".spv")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	v, f := read("Vertex"), read("Fragment")
	if !TileReader(v, f) || !OpaqueAlphaOne(f) {
		_, ok := TileBindings(f)
		t.Errorf("tile reader=%v bindings=%v alpha=%v tags=%v", TileReader(v, f), ok, OpaqueAlphaOne(f), directoryReader(v, f, tileABI))
	}
	if w, ok := FragmentOutputW(f, 1); !ok || w != 0x40000000 {
		t.Errorf("selection W=%x valid=%v", w, ok)
	}
	if _, ok := ReuseBindings(f, Fragment); ok {
		t.Fatal("ordinary stationary proof accepted tile read")
	}
	tag := binary.LittleEndian.AppendUint32(nil, tileABI)
	stale := bytes.ReplaceAll(v, tag, []byte{0, 1, 2, 3})
	if TileReader(stale, f) {
		t.Fatal("stale vertex tag")
	}
	// Change one SPIR-V word at a time in the actual cooked shader.
	// Guard changes must disqualify selection, alpha and idle reuse too.
	check := func(name string, offset int, value uint32) {
		t.Helper()
		x := bytes.Clone(f)
		binary.LittleEndian.PutUint32(x[offset*4:], value)
		_, reuse := TileBindings(x)
		_, selection := FragmentOutputW(x, 1)
		if reuse || selection || OpaqueAlphaOne(x) || TileReader(v, x) {
			t.Fatalf("accepted %s", name)
		}
	}
	s := visibleStage(f, Fragment)
	seen := map[string]bool{}
	for off := 5; off < len(f)/4; {
		word := func(j int) uint32 { return binary.LittleEndian.Uint32(f[(off+j)*4:]) }
		switch op := word(0) & 65535; op {
		case opExecutionMode:
			if word(2) == 9 {
				check("missing early tests", off+2, 7)
				seen["early"] = true
			}
		case opDecorate:
			if word(2) == decorationInputAttachmentIndex {
				check("wrong input attachment", off+3, 1)
				seen["index"] = true
			}
		case 170:
			if s.header(word(3), 2) && s.literal(word(4), tileABI) {
				check("inverted tag", off, word(0)+1)
				seen["tag"] = true
			}
			if s.header(word(3), 0) && s.literal(word(4), 1) {
				check("inverted writer activation", off, word(0)+1)
				seen["writer"] = true
			}
		case opReadTile:
			check("nonlocal coordinates", off+4, word(3))
			seen["location"] = true
		case 245:
			both := s.operands(word(2), 245, 4)
			if both == nil {
				break
			}
			if neg := s.operands(both[2], 168, 1); neg != nil && s.pointer(neg[0]) != 0 {
				check("helper reads", off+5, neg[0])
				seen["helper"] = true
			}
		}
		off += int(word(0) >> 16)
	}
	if len(seen) != 6 {
		t.Fatal("missing mutations", seen)
	}
}

func TestTileExcludesOrdinary(t *testing.T) {
	v, f := reuseModule(t, "pbr.vert"), reuseModule(t, "pbr_opaque.frag")
	if _, ok := TileBindings(f); ok || TileReader(v, f) || TileReader(nil, nil) {
		t.Fatal("accepted ordinary PBR as a local attachment reader")
	}
}
