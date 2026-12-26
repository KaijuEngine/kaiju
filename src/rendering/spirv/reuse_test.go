// Copyright (c) 2015-present Brent Farris. MIT License.

package spirv

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func reuseModule(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../editor/editor_embedded_content/editor_content/renderer/spv/" + name + ".spv")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func checkReuse(t *testing.T, data []byte, stage ExecutionModel, shadow bool, bindings ...uint32) {
	t.Helper()
	check := ReuseBindings
	if shadow {
		check = ReuseShadowBindings
	}
	ds, ok := check(data, stage)
	var got []uint32
	for _, d := range ds {
		got = append(got, d.Binding)
	}
	if !ok || !slices.Equal(got, bindings) {
		t.Fatalf("proof=%v bindings=%v want %v", ok, got, bindings)
	}
}

func TestReuseShaders(t *testing.T) {
	for _, tc := range []struct {
		file     string
		stage    ExecutionModel
		shadow   bool
		bindings []uint32
	}{
		{"combine.vert", Vertex, false, []uint32{0}},
		{"combine.frag", Fragment, false, []uint32{0, 1, 9}},
		{"pbr.vert", Vertex, false, []uint32{0, 12}},
		{"pbr_opaque.frag", Fragment, false, []uint32{0, 1, 2, 3, 8, 12, 13, 14}},
		{"depth.vert", Vertex, true, []uint32{0}},
		{"depth.frag", Fragment, true, nil},
	} {
		t.Run(tc.file, func(t *testing.T) {
			checkReuse(t, reuseModule(t, tc.file), tc.stage, tc.shadow, tc.bindings...)
		})
	}
}

func TestReuseStudio(t *testing.T) {
	dir := os.Getenv("KAIJU_REUSE_MATERIALS")
	if dir == "" {
		t.Skip("set KAIJU_REUSE_MATERIALS to a Studio chart material directory")
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".material" {
			files = append(files, path)
		}
		return err
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("Studio fixtures: %s, %v", dir, err)
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			var material struct {
				Program struct {
					Surface, Shadow struct{ Vertex, Fragment []byte }
				}
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(b, &material); err != nil {
				t.Fatal(err)
			}
			p := material.Program.Surface
			checkReuse(t, p.Vertex, Vertex, false, 0, 12)
			checkReuse(t, p.Fragment, Fragment, false, 0, 1, 2, 3, 8, 12, 13, 14)
			checkReuse(t, material.Program.Shadow.Vertex, Vertex, true, 0)
			checkReuse(t, material.Program.Shadow.Fragment, Fragment, true)
		})
	}
}

func TestReuseGlobalAndMemory(t *testing.T) {
	b := reuseModule(t, "pbr_opaque.frag")
	m, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	iface, err := m.Reflect("main", Fragment)
	if err != nil {
		t.Fatal(err)
	}
	global := iface.Descriptors[0]
	words := make([]uint32, len(b)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	var six, ssbo, undef uint32
	for id, inst := range m.defs {
		if inst.op == opConstant && inst.args[2] == 6 && m.defs[inst.args[0]].op == opTypeInt {
			six = id
		}
		if inst.op == opUndef {
			undef = id
		}
	}
	for _, d := range iface.Descriptors {
		if d.Kind == StorageBuffer {
			ssbo = d.ID
		}
	}
	if six == 0 || ssbo == 0 || undef == 0 {
		t.Fatal("missing fixture operands")
	}
	// Mutate one operand in each otherwise recognized cooked program.
	for label, change := range map[string]func(uint32, []uint32) bool{
		"multiOperandSin": func(op uint32, a []uint32) bool {
			if op == opExtInst && len(a) > 5 {
				a[3] = 13
				return true
			}
			return false
		},
		"precisionOnUniform": func(op uint32, a []uint32) bool {
			if op == opDecorate && a[1] == decorationNoContraction {
				a[0] = global.ID
				return true
			}
			return false
		},
		"readTime": func(op uint32, a []uint32) bool {
			if op == 65 && a[2] == global.ID {
				a[3] = six
				return true
			}
			return false
		},
		"aliasTime": func(op uint32, a []uint32) bool {
			if op == opMemberDecorate && a[0] == global.Block.Type.ID && a[1] == 7 && a[2] == decorationOffset {
				a[3] = 284
				return true
			}
			return false
		},
		"wholeUniform": func(op uint32, a []uint32) bool {
			if op == 61 {
				a[2] = global.ID
				return true
			}
			return false
		},
		"extraBuffer": func(op uint32, a []uint32) bool {
			if op == opDecorate && a[0] == ssbo && a[1] == decorationBinding {
				a[2] = 91
				return true
			}
			return false
		},
		"storeBuffer": func(op uint32, a []uint32) bool {
			if op == 62 {
				a[0] = ssbo
				return true
			}
			return false
		},
		"undefReturn": func(op uint32, a []uint32) bool {
			if op == 62 {
				a[1] = undef
				return true
			}
			return false
		},
		"exposeLoopUndef": func(op uint32, a []uint32) bool {
			if op == 245 && m.defs[a[2]].op == opUndef {
				a[4] = a[2]
				return true
			}
			return false
		},
	} {
		t.Run(label, func(t *testing.T) {
			w := slices.Clone(words)
			for at := 5; at < len(w); at += int(w[at] >> 16) {
				if change(w[at]&65535, w[at+1:at+int(w[at]>>16)]) {
					if _, ok := ReuseBindings(decoderBinary(binary.LittleEndian, w), Fragment); ok {
						t.Fatal("unsafe program accepted")
					}
					return
				}
			}
			t.Fatal("fixture missing instruction")
		})
	}
}

func TestReuseRejectsUnknownPrograms(t *testing.T) {
	for _, file := range []string{"depth.vert", "depth_cube.geom", "pbr_masked.frag"} {
		b := reuseModule(t, file)
		for _, stage := range []ExecutionModel{Vertex, Fragment, Geometry} {
			if _, ok := ReuseBindings(b, stage); ok {
				t.Errorf("unexpected proof for %s stage %d", file, stage)
			}
		}
	}
	b := reuseModule(t, "pbr.vert")
	for _, n := range []int{0, 7, 16, 20, len(b) - 4, len(b) - 1} {
		if _, ok := ReuseBindings(b[:n], Vertex); ok {
			t.Errorf("accepted truncation at %d", n)
		}
	}
	w := make([]uint32, len(b)/4)
	for i := range w {
		w[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	for label, op := range map[string]uint32{"clock": 5056, "subgroup": 333, "atomic": 234, "write": 99, "unknown": 65000} {
		data := slices.Clone(w)
		for i := 5; i < len(data); i += int(data[i] >> 16) {
			if data[i]&65535 == 61 {
				data[i] = data[i]&0xffff0000 | op
				break
			}
		}
		if _, ok := ReuseBindings(decoderBinary(binary.LittleEndian, data), Vertex); ok {
			t.Errorf("accepted %s operation", label)
		}
	}
}

func TestReuseRejectsUnstableInputs(t *testing.T) {
	b := reuseModule(t, "pbr.vert")
	if _, ok := ReuseShadowBindings(b, Vertex); ok {
		t.Fatal("shadow vertex missing projection push")
	}
	for _, builtin := range []uint32{23, 36, 41} { // HelperInvocation, SubgroupSize, SubgroupLocalInvocationId
		data := slices.Clone(b)
		for off := 20; off < len(data); {
			word := binary.LittleEndian.Uint32(data[off:])
			if word&65535 == opDecorate && binary.LittleEndian.Uint32(data[off+8:]) == decorationBuiltIn {
				binary.LittleEndian.PutUint32(data[off+12:], builtin)
				break
			}
			off += int(word>>16) * 4
		}
		if _, ok := ReuseBindings(data, Vertex); ok {
			t.Errorf("accepted unstable built-in %d", builtin)
		}
	}
}

func TestReuseInitialization(t *testing.T) {
	// A loop back edge must not hide an uninitialized first iteration.
	blocks := map[uint32]*reuseBlock{
		1: {next: []uint32{2, 3}},
		2: {writes: 1, next: []uint32{3}},
		3: {reads: 1, next: []uint32{2, 4}},
		4: {reads: 1},
	}
	if reuseInitialized(1, blocks) {
		t.Fatal("read before write")
	}
	blocks[1].writes = 1
	if !reuseInitialized(1, blocks) {
		t.Fatal("missed dominating store")
	}
}
