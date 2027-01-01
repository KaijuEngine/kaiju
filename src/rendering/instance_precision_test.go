package rendering

import (
	"encoding/binary"
	"math"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

// A vector after a single word leaves an implicit alignment gap in the
// CPU struct in F64 builds. That gap must never become a shader attribute.
type precisionDraw struct {
	ShaderDataBase
	ID    uint32
	Tint  matrix.Vec4
	Flags [2]int32
	owner *Mesh
}

func (*precisionDraw) Size() int { return 64 + 4 + 16 + 8 }

func TestPackedDrawPrecision(t *testing.T) {
	d := &precisionDraw{ShaderDataBase: NewShaderDataBase(), ID: 0xff801234,
		Tint: matrix.Vec4{.25, .5, .75, 1}, Flags: [2]int32{-1, 13}}
	model := matrix.Mat4Identity()
	model[12] = 1000000.015625
	d.SetModel(model)
	var scratch instancePacker
	check := func(instance DrawInstance) {
		t.Helper()
		words := unsafe.Slice((*uint32)(scratch.pointer(instance, instance.Size())), instance.Size()/4)
		for i, x := range model {
			if words[i] != math.Float32bits(float32(x)) {
				t.Fatalf("matrix word %d = %08x", i, words[i])
			}
		}
		for i, x := range d.Tint {
			if words[17+i] != math.Float32bits(float32(x)) {
				t.Fatalf("tint word %d = %08x", i, words[17+i])
			}
		}
		if words[16] != d.ID || words[21] != math.MaxUint32 || words[22] != 13 || d.Model() != model {
			t.Fatalf("corrupt shader payload %x or source model %v", words, d.Model())
		}
	}
	check(d)
	d.Tint[0] = .125
	check(WithSkinning(d, &SkinnedShaderDataHeader{}))
}

func TestPackedUIScissors(t *testing.T) {
	want := [4]float32{-math.MaxFloat32, -math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	glyph := (&TextGlyph{}).NewShaderData()
	var scratch instancePacker
	words := unsafe.Slice((*float32)(scratch.pointer(glyph, glyph.Size())), glyph.Size()/4)
	// The model, UVs and two colors precede the scissor in text.vert.
	if clip := [4]float32(words[28:32]); clip != want {
		t.Errorf("unclipped glyph has shader bounds %v", clip)
	}

	paint := newUIPaintConstants(uiRootNode(), &[UIPaintAxes]matrix.Vec4{})
	var push pushWords
	words = unsafe.Slice((*float32)(push.data(&uiPushLayout, unsafe.Pointer(&paint))), len(push))
	// The node clip follows the offset in inc_ui_paint.inl.
	if clip := [4]float32(words[4:8]); clip != want {
		t.Errorf("root node has shader bounds %v", clip)
	}
}

func TestPackedPalettePrecision(t *testing.T) {
	var h SkinnedShaderDataHeader
	poses := []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}
	poses[1][14] = 1234.125
	if !h.SetSkinPalette(poses) || h.SkinNamedDataInstanceSize() != 128 {
		t.Fatal("two GPU joint matrices must occupy 128 bytes")
	}
	payload := unsafe.Slice((*byte)(h.SkinNamedDataPointer()), 128)
	if binary.NativeEndian.Uint32(payload[64+14*4:]) != math.Float32bits(1234.125) {
		t.Fatal("second joint is not stored as consecutive float32 words")
	}
}

func BenchmarkPackDrawInstance(b *testing.B) {
	d := &precisionDraw{ShaderDataBase: NewShaderDataBase()}
	var scratch instancePacker
	scratch.pointer(d, d.Size())
	b.ReportAllocs()
	for b.Loop() {
		d.Tint[0]++
		scratch.pointer(d, d.Size())
	}
}
