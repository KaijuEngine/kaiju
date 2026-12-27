//go:build windows && amd64

package dxil

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStock(t *testing.T) {
	files, err := filepath.Glob(renderer + "/spv/*.spv")
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot enumerate SPIR-V: %v", err)
	}
	expected := 0
	for _, path := range files {
		name := filepath.Base(path)
		if (strings.HasPrefix(name, "ray_") && !strings.HasPrefix(name, "ray_pbr")) || name == "depth_cube.geom.spv" {
			continue
		}
		expected++
		spv, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		b := Lookup(spv)
		if len(b) < 32 || string(b[:4]) != "DXBC" || int(binary.LittleEndian.Uint32(b[24:])) != len(b) || !bytes.Equal(b, LookupName(name)) {
			t.Errorf("missing or stale %s, run go generate ./rendering/dxil", name)
		}
	}
	variants := []string{"vfx_event_cull.comp.spv", "dxr_skin.comp.spv", "dxr_effects", "dxr_indirect", "dxr_resolve", "dxr_library"}
	for shape := range 4 {
		stem := fmt.Sprintf("vfx_billboard_%d.", shape)
		variants = append(variants, stem+"vert.spv", stem+"frag.spv")
	}
	for _, name := range variants {
		if !bytes.HasPrefix(LookupName(name), []byte("DXBC")) {
			t.Fatalf("missing stock variant %s", name)
		}
		expected++
	}
	if len(openStock().names) != expected || Lookup(nil) != nil || LookupName("unknown") != nil {
		t.Fatal("invalid stock index")
	}
}

type slot struct{ register, mask, format uint32 }

// Check the actual DXIL ISG1/OSG1 signature chunks, including component
// packing and system position. A successful dxc invocation for each stage
// separately doesn't guarantee D3D12 will accept the coupled pipeline.
func signature(t *testing.T, name, tag string) map[string]slot {
	t.Helper()
	b := LookupName(name)
	if len(b) < 32 {
		t.Fatalf("missing or truncated DXIL for %s, run go generate ./rendering/dxil", name)
	}
	u32 := func(i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }
	for i := range int(u32(28)) {
		off := int(u32(32 + 4*i))
		if string(b[off:off+4]) != tag {
			continue
		}
		out := make(map[string]slot)
		for j := range int(u32(off + 8)) {
			p := off + 16 + j*32
			s, _, _ := bytes.Cut(b[off+8+int(u32(p+4)):], []byte{0})
			out[fmt.Sprintf("%s%d", s, u32(p+8))] = slot{u32(p + 20), u32(p+24) & 255, u32(p + 16)}
		}
		return out
	}
	t.Fatalf("missing %s in %s", tag, name)
	return nil
}

func TestLinkedSignatures(t *testing.T) {
	check := func(vertex, fragment string) {
		t.Helper()
		vs := signature(t, vertex, "OSG1")
		for k, input := range signature(t, fragment, "ISG1") {
			if (strings.HasPrefix(k, "TEXCOORD") || k == "SV_Position0") && vs[k] != input {
				t.Errorf("%s/%s: %s output %v, input %v", vertex, fragment, k, vs[k], input)
			}
		}
	}
	for shape := range 4 {
		stem := fmt.Sprintf("vfx_billboard_%d.", shape)
		check(stem+"vert.spv", stem+"frag.spv")
	}
	files, err := filepath.Glob(renderer + "/shaders/*.shader")
	if err != nil || len(files) == 0 {
		t.Fatalf("cannot enumerate shader definitions: %v", err)
	}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var s struct{ VertexSpv, FragmentSpv, GeometrySpv string }
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		if s.GeometrySpv != "" || s.VertexSpv == "" || s.FragmentSpv == "" || strings.HasPrefix(s.FragmentSpv, "ray_") {
			continue
		}
		check(s.VertexSpv, s.FragmentSpv)
	}
}
