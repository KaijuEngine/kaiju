package rendering

import (
	"encoding/binary"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
)

func shaderMotionGroup() DrawInstanceGroup {
	g := rigidGroup()
	g.MaterialInstance.Shader.data.Vertex = "wind.vert.spv"
	g.MaterialInstance.Shader.data.InstanceLayout = modelRecord("vec3", "float")
	g.MaterialInstance.motionVariant = &Material{Shader: NewShader(ShaderDataCompiled{
		Vertex: "wind_motion.vert.spv", LayoutGroups: []ShaderLayoutGroup{{Type: "Vertex"}},
	})}
	g.AddInstance(newTestDrawInstance())
	return g
}

func TestShaderMotionCaptureAndPacking(t *testing.T) {
	g := shaderMotionGroup()
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	state := g.viewStateForView(view.Key())
	var m rigidMotionFrame
	capture := func(time matrix.Float, value uint32, history bool) {
		m.reset()
		m.custom.pending.camera = matrix.Vec4{1, 2, 3, time}
		g.CaptureDataForView(LightsForRender{}, view)
		raw := state.frameData.raw[mat4Size:]
		binary.NativeEndian.PutUint32(raw, value)
		binary.NativeEndian.PutUint32(raw[12:], value+1)
		m.capture(&g, state, history)
		clear(raw)
	}
	capture(7, 11, false)
	m.submitted()
	capture(8, 11, true)
	if m.hasChanges() {
		t.Fatal("a clock unused by displacement triggered a motion draw")
	}
	capture(9, 22, true) // discard this recording
	capture(10, 31, true)
	c := &m.custom
	if !m.hasChanges() || len(c.draws) != 1 || len(c.batches) != 1 || g.Mesh.deformPositions != nil {
		t.Fatal("expected a programmable draw without CPU vertex tracking")
	}
	// Five camera words, two header words, two records of six words each.
	const size = 19 * 16
	if c.uploadSize(size) != size || c.uploadSize(size-1) != 0 {
		t.Fatal("incorrect programmable motion storage limit")
	}
	vp := matrix.Mat4Identity()
	dst := make([]byte, size)
	c.pack(dst, vp)
	if readMat4(dst) != vp || *(*[4]float32)(unsafe.Pointer(&dst[64])) != ([4]float32{1, 2, 3, 7}) {
		t.Fatal("previous camera or time came from a discarded recording")
	}
	for at, want := range map[int]uint32{80: 7, 84: 13, 88: 0, 92: 0, 96: 0, 11 * 16: 31, 11*16 + 12: 0, 12 * 16: 32, 17 * 16: 11, 17*16 + 12: 0, 18 * 16: 12} {
		if got := binary.NativeEndian.Uint32(dst[at:]); got != want {
			t.Fatalf("word at byte %d = %d, want %d", at, got, want)
		}
	}
	m.submitted()
	g.MaterialInstance.motionVariant.motionTime = true
	capture(11, 31, true)
	if len(c.draws) != 1 || len(c.draws[0].previous.record) == 0 {
		t.Fatal("time-only displacement lost the previous pose")
	}
	m.submitted()
	if n := testing.AllocsPerRun(100, func() {
		capture(c.previous.camera[3]+1, 31, true)
		c.pack(dst, vp)
		m.submitted()
	}); n != 0 {
		t.Fatalf("steady state allocated %g times", n)
	}
}

func TestShaderMotionFreshAndViewInputs(t *testing.T) {
	g := shaderMotionGroup()
	motion := g.MaterialInstance.motionVariant
	motion.motionView = true
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	g.CaptureDataForView(LightsForRender{}, view)
	state := g.viewStateForView(view.Key())
	var m rigidMotionFrame
	capture := func(x matrix.Float, fresh bool) {
		t.Helper()
		m.custom.pending.camera[0] = x
		m.capture(&g, state, true)
		if len(m.custom.draws) != 1 || (len(m.custom.draws[0].previous.record) == 0) != fresh {
			t.Fatalf("expected one shader draw with fresh=%t", fresh)
		}
		m.submitted()
	}
	capture(1, true)
	capture(2, false)
	g.Mesh.geometryRevision++
	capture(2, true)
	motion.Shader.data.LayoutGroups = []ShaderLayoutGroup{{Type: "Vertex", SHA256: "recompiled"}}
	capture(2, true)
	state.geometry.culled = true
	m.capture(&g, state, true)
	if !m.hasChanges() || len(m.custom.draws) > 0 {
		t.Fatal("departure did not invalidate stationary history")
	}
	m.submitted()
	state.geometry.culled = false
	capture(2, true)
}

func TestShaderMotionSubmittedLights(t *testing.T) {
	// motion_light.glsl reads seven uvec4 words per GPULightInfo.
	var l GPULightInfo
	if motionLightsPlan.size != 112*MaxLocalLights || (unsafe.Sizeof(matrix.Float(0)) == 4 && (unsafe.Sizeof(l) != 112 || unsafe.Offsetof(l.Position) != 0 || unsafe.Offsetof(l.Intensity) != 12 ||
		unsafe.Offsetof(l.Direction) != 16 || unsafe.Offsetof(l.Cutoff) != 28 ||
		unsafe.Offsetof(l.Ambient) != 32 || unsafe.Offsetof(l.OuterCutoff) != 44 ||
		unsafe.Offsetof(l.Diffuse) != 48 || unsafe.Offsetof(l.Constant) != 60 ||
		unsafe.Offsetof(l.Specular) != 64 || unsafe.Offsetof(l.Linear) != 76 ||
		unsafe.Offsetof(l.Quadratic) != 80 || unsafe.Offsetof(l.NearPlane) != 84 ||
		unsafe.Offsetof(l.FarPlane) != 88 || unsafe.Offsetof(l.Type) != 92 ||
		unsafe.Offsetof(l.ShadowIndex) != 96 || unsafe.Offsetof(l.ClusterRange) != 100)) {
		t.Fatal("shader motion light layout changed")
	}
	g := shaderMotionGroup()
	g.AddInstance(newTestDrawInstance())
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	g.CaptureDataForView(LightsForRender{}, view)
	state := g.viewStateForView(view.Key())
	var m rigidMotionFrame
	c := &m.custom
	var lights [MaxLocalLights]GPULightInfo
	capture := func(intensity float32) {
		m.reset()
		lights[3] = GPULightInfo{Intensity: intensity, Direction: matrix.Vec3{1, 2, 3}, Type: int32(LightTypeSpot)}
		c.captureLights(&lights)
		m.capture(&g, state, true)
	}
	capture(5)
	submitted := lights
	m.submitted()
	capture(7)
	if m.hasChanges() {
		t.Fatal("light change triggered a draw for a shader independent of lighting")
	}
	g.MaterialInstance.motionVariant.motionLight = true
	capture(8) // discard this recording
	capture(9)
	if len(c.draws) != 2 || !c.uploadLights {
		t.Fatal("light-only displacement did not schedule both draws")
	}
	const size = (5 + 2*(2+2*6) + 7*MaxLocalLights) * 16
	if c.uploadSize(size) != size || c.uploadSize(size-1) != 0 {
		t.Fatal("expected one shared light array within the storage limit")
	}
	dst := make([]byte, size)
	vp := matrix.Mat4Identity()
	c.pack(dst, vp)
	for i := range c.draws {
		header := dst[shaderMotionPrefix+i*2*jointHeaderSize:]
		base := binary.NativeEndian.Uint32(header[20:])
		words := (*[28]float32)(unsafe.Pointer(&dst[int(base)*16+3*112]))
		if base != 9 || words[3] != submitted[3].Intensity || words[4] != 1 || words[5] != 2 || words[6] != 3 || binary.NativeEndian.Uint32(dst[int(base)*16+3*112+92:]) != uint32(submitted[3].Type) {
			t.Fatal("light offset or previous submitted lighting was lost")
		}
	}
	m.submitted()
	capture(9)
	if m.hasChanges() || c.uploadLights {
		t.Fatal("unchanged lights still scheduled motion")
	}
	if n := testing.AllocsPerRun(100, func() {
		capture(lights[3].Intensity + 1)
		c.pack(dst, vp)
		m.submitted()
	}); n != 0 {
		t.Fatalf("steady state allocated %g times", n)
	}
}

func TestMotionInPlaceTextureUpdates(t *testing.T) {
	for _, kind := range []string{"rigid", "skinned", "programmable", "programmable-d3d12"} {
		t.Run(kind, func(t *testing.T) {
			g := rigidGroup()
			switch kind {
			case "rigid":
				g.AddInstance(newTestDrawInstance())
			case "skinned":
				g = skinnedMotionGroup(t, "pbr_skinned", 1)
			case "programmable", "programmable-d3d12":
				g = shaderMotionGroup()
				g.MaterialInstance.motionVariant.Shader.data.LayoutGroups[0].Layouts = []ShaderLayout{
					{Binding: 1, Count: 1, Kind: spirv.CombinedImageSampler},
				}
			}
			texture := &Texture{}
			g.MaterialInstance.Textures = []*Texture{texture}
			view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
			g.CaptureDataForView(LightsForRender{}, view)
			state := g.viewStateForView(view.Key())
			if kind == "programmable-d3d12" {
				g.MaterialInstance.Shader.frameProgram = &frameProgram{}
			} else {
				state.imageInfos = make([]gpu_types.DescriptorImageInfo, 1)
			}
			var m rigidMotionFrame
			m.capture(&g, state, false)
			m.submitted()
			m.capture(&g, state, true)
			if m.hasChanges() {
				t.Fatal("unchanged texture lost its history")
			}
			texture.contentRevision++
			for range 2 { // Discard the first recording and retry.
				m.reset()
				m.capture(&g, state, true)
				if kind == "programmable-d3d12" && (len(m.custom.batches) != 1 || len(m.custom.batches[0].textures) != 1 || m.custom.batches[0].textures[0] != texture) {
					t.Fatal("D3D12 motion lost the surface texture")
				}
				if !(len(m.draws) == 1 && m.draws[0].fresh ||
					len(m.skin.draws) == 1 && m.skin.draws[0].fresh ||
					len(m.custom.draws) == 1 && len(m.custom.draws[0].previous.record) == 0) {
					t.Fatal("reused history after an in-place texture update")
				}
			}
			m.submitted()
			m.capture(&g, state, true)
			if m.hasChanges() {
				t.Fatal("texture revision did not settle after successful submission")
			}
		})
	}
}
