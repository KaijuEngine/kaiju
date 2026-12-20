package integration_testing

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

// Both vertex modules share one handwritten displacement function. Use
// Basic's color slot as two vec2s for velocity and constant offset. The
// split texture is solid green, so reading its green channel exercises
// vertex texture descriptors without changing the measured velocity.
const temporalNativeVertex = `#version 460
#define VERTEX_SHADER
#define SAMPLER_COUNT 1
#ifdef MOTION
#define SKINNING
#else
#define LAYOUT_VERT_COLOR 0
#define LAYOUT_VERT_FLAGS 1
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_FLAGS 1
#define LAYOUT_FRAG_POS 2
#define LAYOUT_FRAG_TEX_COORDS 3
#define LAYOUT_FRAG_NORMAL 4
#define LAYOUT_FRAG_VIEW_DIR 5
#endif
#include "kaiju.glsl"

vec4 displaced(mat4 world, vec4 shift, float clockTime) {
	vec2 delta = (shift.xy * clockTime + shift.zw) * textureLod(textures[0], UV0, 0.0).g;
	return world * vec4(Position.xy + delta, Position.z, 1.0);
}
#ifdef MOTION
vec4 motionPoint(uint recordBase, uvec2 joints, vec4 eyeTime) {
	mat4 world = skinJoint(uvec2(recordBase, 1u), 0);
	return displaced(world, uintBitsToFloat(skinData[recordBase+4u]), eyeTime.w);
}
#include "motion_vertex.glsl"
#else
void main() {
	vec4 p = displaced(model, color, time);
	gl_Position = projection * view * p;
	fragColor = vec4(1.0);
	fragFlags = flags;
	fragPos = p.xyz;
	fragTexCoords = UV0;
	fragNormal = mat3(model) * Normal;
	fragViewDir = cameraPosition.xyz - p.xyz;
}
#endif
`

// Exercise the normal .material and .shader loaders. All generated assets
// live in a test-only directory until the shader cache consumes both modules.
func temporalNativeMaterial(host *engine.Host) *rendering.Material {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	dir, err := os.MkdirTemp("", "kaiju-native-motion-")
	must(err)
	defer os.RemoveAll(dir)
	write := func(name string, data any) string {
		path := filepath.Join(dir, name)
		raw, err := json.Marshal(data)
		must(err)
		must(os.WriteFile(path, raw, 0600))
		return path
	}
	build := func(name, fragment, draw string, extra ...string) string {
		dst := filepath.Join(dir, name+".vert.spv")
		args := []string{"-O", "-I", "src/editor/editor_embedded_content/editor_content/renderer/src", "-fshader-stage=vertex", "-o", dst}
		cmd := exec.Command("glslc", append(append(args, extra...), "-")...)
		cmd.Stdin = strings.NewReader(temporalNativeVertex)
		if msg, err := cmd.CombinedOutput(); err != nil {
			panic(fmt.Errorf("%s: %w: %s", name, err, msg))
		}
		vert, err := os.ReadFile(dst)
		must(err)
		frag, err := host.AssetDatabase().Read(fragment)
		must(err)
		sd := rendering.ShaderData{Name: name, DrawInstanceData: draw, VertexSpv: dst, FragmentSpv: fragment}
		must(rendering.ReflectShader(&sd, map[string][]byte{"Vertex": vert, "Fragment": frag}))
		return write(name+".shader", sd)
	}
	path := write("displaced.material", rendering.MaterialData{
		Shader:       build("displaced", "basic.frag.spv", "basic"),
		MotionShader: build("displaced-motion", "rigid_motion.frag.spv", "", "-DMOTION"),
		RenderPass:   "opaque.renderpass", ShaderPipeline: "basic.shaderpipeline",
		Textures: []rendering.MaterialTextureData{{Texture: "square.png"}},
	})
	mat, err := host.MaterialCache().Material(path)
	must(err)
	host.RunOnRenderThread(func(*rendering.GPUDevice) { host.ShaderCache().CreatePending() })
	return mat
}

func newTemporalNativeCards(host *engine.Host, split *rendering.Texture, unit matrix.Float, main, pane *rendering.RenderView) ([]*matrix.Transform, func(int)) {
	mat := temporalNativeMaterial(host).CreateInstance([]*rendering.Texture{split})
	mesh := rendering.NewMeshQuad(host.MeshCache())
	var data [4]*shader_data_registry.ShaderDataStandard
	cards := make([]*matrix.Transform, len(data))
	for i := range cards {
		cards[i] = new(matrix.Transform)
		cards[i].SetupRawTransform()
		data[i] = shader_data_registry.Create("basic").(*shader_data_registry.ShaderDataStandard)
		host.Drawings.AddDrawing(rendering.Drawing{Material: mat, Mesh: mesh, ShaderData: data[i]})
	}
	var start [2]matrix.Vec3
	return cards, func(frame int) {
		main.SetShaderTime(matrix.Float(frame))
		pane.SetShaderTime(matrix.Float(frame) * 1.5)
		for i, d := range data {
			m := cards[i].WorldMatrix()
			center := cards[i].Position()
			if i < 2 {
				if frame == 0 {
					start[i] = center
				}
				m[12], m[13] = start[i][0], start[i][1]
				d.SetModel(m)
				m[12], m[13] = 0, 0
				m.Inverse()
				v := m.TransformPoint(matrix.Vec3{matrix.Float(1-2*i) * 6 * unit, 0, 0})
				d.Color = matrix.Color{float32(v[0]), float32(v[1]), 0, 0}
			} else {
				m[12], m[13] = 0, 0
				d.SetModel(m)
				m.Inverse()
				p := m.TransformPoint(center)
				d.Color = matrix.Color{0, 0, float32(p[0]), float32(p[1])}
			}
		}
	}
}
