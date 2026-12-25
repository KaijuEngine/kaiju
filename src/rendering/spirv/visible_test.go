// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func checkVisibleSurface(t *testing.T, vertex, fragment []byte) {
	t.Helper()
	if !VisibleSurface(vertex, fragment) {
		_, vr := ReuseBindings(vertex, Vertex)
		fr := OpaqueAlphaOne(fragment)
		if !vr || !fr {
			t.Fatalf("not supported cooked modules: vertex=%v opaque=%v", vr, fr)
		}
		v, f := visibleStage(vertex, Vertex), visibleStage(fragment, Fragment)
		if v == nil || f == nil {
			t.Fatalf("descriptor mismatch: vertex=%v fragment=%v", v != nil, f != nil)
		}
		t.Fatalf("shader rejected: position=%v vertex accesses=%v reader=%v", v.rigidPosition(), v.readsSafe(visiblePixel{}, false), f.pixelReader())
	}
	// Displace mesh x by 1 just before the rigid matrix multiply. The
	// modified graph keeps the entire input and descriptor interface.
	bad := displacedVertex(t, vertex)
	if _, ok := ReuseBindings(bad, Vertex); !ok || VisibleSurface(bad, fragment) {
		t.Fatal("expected a valid cooked vertex module with unsupported displacement")
	}
}

func displacedVertex(t *testing.T, vertex []byte) []byte {
	t.Helper()
	v := visibleStage(vertex, Vertex)
	for _, i := range v.body {
		if i.op != 145 {
			continue
		}
		a := v.body[i.args[3]]
		if a.op != 80 || len(a.args) != 6 || !v.literal(a.args[5], 0x3f800000) {
			continue
		}
		offset := 4 * a.offset
		dst := make([]byte, 0, len(vertex)+20)
		dst = append(dst, vertex[:offset]...)
		for _, x := range []uint32{5<<16 | 129, v.defs[a.args[5]].args[0], v.Bound, a.args[2], a.args[5]} {
			dst = binary.LittleEndian.AppendUint32(dst, x)
		}
		dst = append(dst, vertex[offset:]...)
		binary.LittleEndian.PutUint32(dst[12:], v.Bound+1)
		binary.LittleEndian.PutUint32(dst[offset+20+12:], v.Bound)
		return dst
	}
	t.Fatal("missing model space input")
	return nil
}

func TestVisibleSurface(t *testing.T) {
	v, f := reuseModule(t, "pbr.vert"), reuseModule(t, "pbr_opaque.frag")
	checkVisibleSurface(t, v, f)
	if !CacheReader(v, f) {
		t.Fatal("missing cache ABI")
	}
	for i, stage := range [][]byte{v, f} {
		tag := binary.LittleEndian.AppendUint32(nil, 0x53434636)
		stages := [][]byte{v, f}
		stages[i] = bytes.ReplaceAll(stage, tag, []byte{1, 2, 3, 4})
		if CacheReader(stages[0], stages[1]) {
			t.Fatal("stale cache ABI", i)
		}
	}
	if VisibleSurface(f, v) || VisibleSurface(nil, f) || VisibleSurface(v, f[:len(f)-4]) ||
		VisibleSurface(reuseModule(t, "combine.vert"), f) || VisibleSurface(v, reuseModule(t, "combine.frag")) {
		t.Fatal("accepted unrelated or malformed modules")
	}
}

func TestPieceReader(t *testing.T) {
	v, f := reuseModule(t, "pbr.vert"), reuseModule(t, "pbr_opaque.frag")
	if !VisibleSurface(v, f) || !PieceReader(v, f) {
		t.Fatal("missing private piece reader")
	}
	// A valid cache reader may predate the piece ABI in either stage.
	// Also reject a module retaining the literal but inverting the test.
	for i, stage := range []ExecutionModel{Vertex, Fragment} {
		data := [][]byte{v, f}
		s := visibleStage(data[i], stage)
		changed := false
		for _, inst := range s.body {
			if inst.op != 170 || !s.header(inst.args[2], 2) || !s.literal(inst.args[3], 0x50434531) {
				continue
			}
			for _, mutation := range []struct {
				word  int
				value uint32
			}{
				{s.defs[inst.args[3]].offset + 3, 0x50434530},
				{inst.offset, 5<<16 | 171}, // IEqual -> INotEqual
			} {
				x := [][]byte{v, f}
				x[i] = slices.Clone(data[i])
				binary.LittleEndian.PutUint32(x[i][4*mutation.word:], mutation.value)
				if _, ok := ReuseBindings(x[i], stage); !ok || !CacheReader(x[0], x[1]) || PieceReader(x[0], x[1]) {
					t.Fatal("failed to isolate private piece eligibility", stage, mutation)
				}
			}
			changed = true
			break
		}
		if !changed {
			t.Fatal("no private piece comparison", stage)
		}
	}
}

func TestVisibleSurfaceStudio(t *testing.T) {
	checkVisibleArchives(t, "KAIJU_VISIBLE_ARCHIVES", true)
}

func TestVisibleSurfaceLegacyStudio(t *testing.T) {
	checkVisibleArchives(t, "KAIJU_LEGACY_VISIBLE_ARCHIVES", false)
}

// Optional local fixtures from unobfuscated release archives. Use exactly
// the serialized Studio surface stages including any optimized-away inputs.
func checkVisibleArchives(t *testing.T, key string, compatible bool) {
	t.Helper()
	archives := filepath.SplitList(os.Getenv(key))
	if len(archives) == 0 {
		t.Skipf("set %s to release archives containing Studio PBR controls", key)
	}
	for _, path := range archives {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, blob := range bytes.Split(data, []byte(`"Surface":`))[1:] {
			var s struct{ Vertex, Fragment []byte }
			if err := json.NewDecoder(bytes.NewReader(blob)).Decode(&s); err != nil {
				t.Fatal(err)
			}
			if compatible {
				checkVisibleSurface(t, s.Vertex, s.Fragment)
			} else if _, ok := ReuseBindings(s.Vertex, Vertex); !ok || !OpaqueAlphaOne(s.Fragment) || VisibleSurface(s.Vertex, s.Fragment) {
				t.Fatal("expected supported opaque stages with a legacy reader")
			}
			count++
		}
		if count == 0 {
			t.Fatal("missing Studio controls")
		}
		t.Logf("%s: %d Studio surfaces", filepath.Base(filepath.Dir(filepath.Dir(path))), count)
	}
}

func TestVisibleSurfaceStale(t *testing.T) {
	v, f := reuseModule(t, "pbr.vert"), reuseModule(t, "pbr_opaque.frag")
	bad := slices.Clone(f)
	word := binary.LittleEndian.AppendUint32(nil, visibleABI)
	if bytes.Count(bad, word) != 1 {
		t.Fatal("need a single visible tag")
	}
	bad[bytes.Index(bad, word)] ^= 1
	if VisibleSurface(v, bad) {
		t.Fatal("accepted stale reader")
	}
}

// Keep every declaration and the visible tag. An unrelated constant,
// incorrect decode, changed projection or unguarded read must not qualify.
func TestVisibleSurfaceMutations(t *testing.T) {
	vertex, fragment := reuseModule(t, "pbr.vert"), reuseModule(t, "pbr_opaque.frag")
	v, f := visibleStage(vertex, Vertex), visibleStage(fragment, Fragment)
	change := func(name string, s *visibleShader, word int, value uint32) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			x, y := vertex, fragment
			if s == v {
				x = slices.Clone(vertex)
				binary.LittleEndian.PutUint32(x[word*4:], value)
				if _, ok := ReuseBindings(x, Vertex); !ok {
					t.Fatal("changed generic vertex eligibility")
				}
			} else {
				y = slices.Clone(fragment)
				binary.LittleEndian.PutUint32(y[word*4:], value)
				if !OpaqueAlphaOne(y) {
					t.Fatal("changed generic fragment eligibility")
				}
			}
			if VisibleSurface(x, y) {
				t.Fatal("accepted incompatible shader")
			}
		})
	}
	checks := 0
	for _, i := range v.body {
		switch i.op {
		case 146: // Replace the projection with a second view matrix.
			change("camera", v, i.offset+3, i.args[3])
			checks++
		case 170:
			if v.header(i.args[2], 2) && v.literal(i.args[3], 0x43485254) {
				change("vertex treats visible as atlas data", v, v.defs[i.args[3]].offset+3, visibleABI)
				checks++
			}
		}
	}
	for _, i := range f.body {
		switch i.op {
		case 170:
			if f.header(i.args[2], 2) && f.literal(i.args[3], visibleABI) {
				change("inverted tag branch", f, i.offset, 5<<16|171)
				checks++
			}
		case 176:
			size := f.operands(i.args[3], 80, 2)
			if size != nil && f.header(size[0], 1) && f.header(size[1], 3) {
				change("inclusive pixel bound", f, i.offset, 5<<16|178)
				checks++
			}
		case 80:
			if len(i.args) != 5 {
				continue
			}
			rg, b := f.half(i.args[2], 0), f.half(i.args[4], 0)
			xy := f.pixelAddress(rg, b)
			if xy == 0 {
				continue
			}
			coord := f.body[f.body[xy].args[2]]
			change("repeat x for y", f, coord.offset+6, 0)
			change("blue from red", f, i.offset+5, i.args[2])
			next := f.body[f.body[b].args[4]]
			change("blue from wrong plane", f, next.offset+4, next.args[2])
			checks += 3
		}
	}
	if checks != 7 {
		t.Fatalf("exercised %d of 7 mutations", checks)
	}
}
