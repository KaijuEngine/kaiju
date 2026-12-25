// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestOpaqueRelayContract(t *testing.T) {
	v, f := stockStage(t, "pbr.vert"), stockStage(t, "pbr_opaque.frag")
	if opaqueRelayVertex(v) || spirv.RelayReader(v, f) {
		t.Fatal("ordinary PBR has a different varying layout and no relay")
	}
	// Exercise tag matching even without a cooked relay project.
	replaceTag := func(b []byte) []byte {
		from := binary.LittleEndian.AppendUint32(nil, 0x50434531)
		to := binary.LittleEndian.AppendUint32(nil, 0x524c5931)
		return bytes.ReplaceAll(b, from, to)
	}
	a, b := replaceTag(v), replaceTag(f)
	if !spirv.RelayReader(a, b) || spirv.RelayReader(a, f) || spirv.RelayReader(v, b) || opaqueRelayVertex(a) {
		t.Fatal("both material stages must match and the tag cannot certify the varying layout")
	}
	_, data := atlasShaderPair(t)
	c := data.Compile()
	layout := c.ToDescriptorSetLayoutStructure()
	if !opaqueRelayBindings(layout) {
		t.Fatal("expected the ordinary GI descriptor layout")
	}
	for i, d := range layout.Types {
		if d.Binding != surfaceGIBinding && d.Binding != surfaceGIAtlasBinding {
			continue
		}
		layout.Types[i].Flags = vc.ShaderStageVertexBit
		if opaqueRelayBindings(layout) {
			t.Fatalf("missing fragment visibility at %d", d.Binding)
		}
		layout.Types[i] = d
	}
}

// Embedded writer code is fixed at build time, unlike the material stages.
// Without early tests a losing fragment could overwrite the winner's word.
func TestOpaqueRelayWriter(t *testing.T) {
	code := opaqueRelayCode()
	if !surfaceRequestStores {
		if len(code) != 0 {
			t.Fatal("writer compiled without fragment storage")
		}
		return
	}
	m, err := spirv.Parse(code)
	if err != nil {
		t.Fatal(err)
	}
	f, err := m.Reflect("main", spirv.Fragment)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Inputs) != 5 || !opaqueRelayVaryings(f.Inputs) || f.Inputs[4].BuiltIn == nil || *f.Inputs[4].BuiltIn != 15 ||
		len(f.Outputs) != 0 || len(f.Descriptors) != 2 || len(f.PushConstants) != 0 || len(f.SpecializationConstants) != 0 {
		t.Fatal("writer stage interface")
	}
	var modes uint32
	for _, mode := range f.ExecutionModes {
		if mode.IDs || len(mode.Operands) != 0 || (mode.Mode != 7 && mode.Mode != 9) {
			t.Fatal("unexpected writer mode", mode)
		}
		modes |= 1 << mode.Mode
	}
	if modes != 1<<7|1<<9 {
		t.Fatal("writer requires OriginUpperLeft and EarlyFragmentTests")
	}
	field, atlas := f.Descriptors[0], f.Descriptors[1]
	if field.Set != 0 || field.Binding != surfaceGIBinding || field.Count != 1 || field.Kind != spirv.StorageBuffer ||
		field.NonReadable || field.NonWritable || field.Block == nil || field.Block.RuntimeStride != 4 || field.Block.RuntimeOffset != 0 ||
		atlas.Set != 0 || atlas.Binding != surfaceGIAtlasBinding || atlas.Count != 1 || atlas.Kind != spirv.CombinedImageSampler ||
		atlas.Image == nil || atlas.Image.Dim != "2D" || atlas.Image.Arrayed || atlas.Image.Multisampled || atlas.Image.Scalar.Kind != spirv.Float {
		t.Fatal("writer resources")
	}
	for i := range 4 {
		v := f.Inputs[i]
		f.Inputs[i].Flat = !v.Flat
		if opaqueRelayVaryings(f.Inputs) {
			t.Fatal("accepted wrong interpolation", i)
		}
		f.Inputs[i] = v
	}
}

func TestOpaqueRelayMaterial(t *testing.T) {
	prefix := os.Getenv("KAIJU_GI_RELAY_MODULES")
	if prefix == "" {
		t.Skip("set KAIJU_GI_RELAY_MODULES to the cooked pair's path prefix")
	}
	read := func(stage string) []byte {
		b, err := os.ReadFile(prefix + stage + ".spv")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	v, f := read("Vertex"), read("Fragment")
	if b, ok := spirv.ReuseBindings(v, spirv.Vertex); !ok || !stationaryBindings(b, true, false) {
		t.Errorf("vertex reuse=%v descriptors=%v", ok, b)
	}
	if _, ok := spirv.ReuseBindings(f, spirv.Fragment); !ok || !spirv.OpaqueAlphaOne(f) {
		t.Errorf("fragment reuse=%v alphaOne=%v", ok, spirv.OpaqueAlphaOne(f))
	}
	if !spirv.RelayReader(v, f) || !opaqueRelayVertex(v) {
		t.Errorf("relay tag=%v vertex=%v", spirv.RelayReader(v, f), opaqueRelayVertex(v))
	}
	d := ShaderData{Name: "relay"}
	if err := ReflectShader(&d, map[string][]byte{"Vertex": v, "Fragment": f}); err != nil {
		t.Fatal(err)
	}
	c := d.Compile()
	if !c.surfaceGI || !c.surfaceGIVertex || !c.surfaceGIAtlas || !opaqueRelayBindings(c.ToDescriptorSetLayoutStructure()) {
		t.Fatal("missing relay descriptors")
	}
}

func TestOpaqueDepthPrecision(t *testing.T) {
	for _, pair := range [][2]gpu_types.Format{
		{gpu_types.FormatX8D24UnormPack32, gpu_types.FormatD24UnormS8Uint},
		{gpu_types.FormatD16Unorm, gpu_types.FormatD16UnormS8Uint},
		{gpu_types.FormatD32Sfloat, gpu_types.FormatD32SfloatS8Uint},
	} {
		if opaqueStencilFormat(pair[0]) != pair[1] || opaqueStencilFormat(pair[1]) != pair[1] || !formatHasStencil(pair[1]) {
			t.Fatal("precision conversion", pair)
		}
	}
}

// Four quantized depths including the clear plane. Enumerate both triangle
// windings and all orders of sequences up to five fragments at a pixel.
func TestOpaqueDepthFirstWinner(t *testing.T) {
	base := vk.PipelineDepthStencilStateCreateInfo{DepthTestEnable: vc.True, DepthWriteEnable: vc.True, DepthCompareOp: vc.CompareOpLess}
	write, shade := opaqueDepthStates(base)
	if write.DepthWriteEnable != vc.True || write.DepthCompareOp != vc.CompareOpLess || shade.DepthWriteEnable != vc.False || shade.DepthCompareOp != vc.CompareOpEqual {
		t.Fatal("depth operations")
	}
	for _, s := range []vk.PipelineDepthStencilStateCreateInfo{write, shade} {
		if s.StencilTestEnable != vc.True || s.DepthTestEnable != vc.True || s.Front != s.Back || s.Front.FailOp != vc.StencilOpKeep || s.Front.DepthFailOp != vc.StencilOpKeep || s.Front.WriteMask != 1 || s.Front.CompareMask != 1 || s.Front.Reference != 1 {
			t.Fatal("stencil states", s)
		}
	}
	if write.Front.CompareOp != vc.CompareOpAlways || write.Front.PassOp != vc.StencilOpReplace || shade.Front.CompareOp != vc.CompareOpEqual || shade.Front.PassOp != vc.StencilOpZero {
		t.Fatal("stencil operations")
	}
	checkDepthWinner(t, 0xaa, write, shade)
	relayWrite, incident := opaqueRelayStates(write, shade)
	for _, s := range []vk.PipelineDepthStencilStateCreateInfo{relayWrite, incident} {
		mask := uint32(2)
		if s.DepthWriteEnable == vc.True {
			mask = 3
		}
		if s.Front != s.Back || s.Front.WriteMask != mask || s.Front.CompareMask != mask || s.Front.Reference != mask {
			t.Fatal("relay stencil state", s)
		}
	}
	checkDepthWinner(t, 0xa8, relayWrite, incident, shade)
	checkDepthWinner(t, 0xa8, relayWrite, shade)
}

func TestOpaqueIncidentOrder(t *testing.T) {
	for _, c := range []struct{ tile, winner, separate bool }{
		{false, false, true}, {false, true, true},
		{true, false, false}, {true, true, true},
	} {
		if separateIncidentPass(c.tile, c.winner) != c.separate {
			t.Fatal("wrong incident order", c)
		}
	}
}

func checkDepthWinner(t *testing.T, clear uint32, passes ...vk.PipelineDepthStencilStateCreateInfo) {
	t.Helper()
	for n, limit := 0, 1; n <= 5; n, limit = n+1, limit*8 {
		for pattern := 0; pattern < limit; pattern++ {
			depth, expected := 3, -1
			for i := range n {
				z := pattern >> (i * 3) & 3
				if z < depth {
					expected, depth = i, z
				}
			}
			zbuf, stencil := 3, clear
			for pass, s := range passes {
				selected := -1
				for i := range n {
					sample := pattern >> (i * 3)
					z := sample & 3
					face := s.Front
					if sample&4 != 0 {
						face = s.Back
					}
					if face.CompareOp == vc.CompareOpEqual && stencil&face.CompareMask != face.Reference&face.CompareMask {
						continue
					}
					if s.DepthCompareOp == vc.CompareOpEqual && z != zbuf || s.DepthCompareOp == vc.CompareOpLess && z >= zbuf {
						continue
					}
					if s.DepthWriteEnable == vc.True {
						zbuf = z
					}
					stencil &= ^face.WriteMask
					if face.PassOp == vc.StencilOpReplace {
						stencil |= face.Reference & face.WriteMask
					}
					if pass > 0 {
						if selected >= 0 {
							t.Fatal("shaded more than once")
						}
						selected = i
					}
				}
				if zbuf != depth || pass > 0 && expected != selected {
					t.Fatalf("count %d pattern %x pass %d: depth %d winner %d want %d", n, pattern, pass, zbuf, selected, expected)
				}
			}
			want := clear
			if expected >= 0 && len(passes) == 2 && passes[0].Front.WriteMask == 3 {
				want |= 2 // relay-capable material with the intermediate draw disabled
			}
			if stencil != want {
				t.Fatalf("count %d pattern %x: stencil %x want %x", n, pattern, stencil, want)
			}
		}
	}
}
