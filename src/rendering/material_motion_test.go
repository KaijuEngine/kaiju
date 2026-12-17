package rendering

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestNativeMotionCompanion(t *testing.T) {
	cache, db := materialCacheForTest()
	shaders := cache.device.Painter.caches.ShaderCache()
	cache.device.LogicalDevice.renderPassCache["rigid_motion"] = &RenderPass{construction: RenderPassDataCompiled{Name: "rigid_motion"}}
	asset := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for _, name := range []string{"opaque.renderpass", "rigid_motion.renderpass"} {
		db.AddFile(name, asset("passes/"+name))
	}
	for _, name := range []string{"basic.shaderpipeline", "rigid_motion.shaderpipeline"} {
		db.AddFile(name, asset("pipelines/"+name))
	}
	db.AddFile("wind", []byte(`{"Shader":"surface","MotionShader":"motion","RenderPass":"opaque.renderpass","ShaderPipeline":"basic.shaderpipeline"}`))
	// Assemble the reflected contract using the real engine global and
	// palette blocks. Shader creation stays pending in this CPU fixture.
	var surface, motion ShaderData
	if err := json.Unmarshal(asset("shaders/basic.shader"), &surface); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(asset("shaders/skinned_motion.shader"), &motion); err != nil {
		t.Fatal(err)
	}
	save := func(name string, shader ShaderData) {
		t.Helper()
		raw, err := json.Marshal(shader)
		if err != nil {
			t.Fatal(err)
		}
		db.AddFile(name, raw)
	}
	surface.VertexSpv = "wind.vert.spv"
	save("surface", surface)
	motion.Name, motion.VertexSpv = "wind-motion", "wind-motion.vert.spv"
	motion.InstanceLayout = modelRecord()
	save("motion", motion)
	if _, err := cache.Material("wind"); err == nil || len(shaders.pendingShaders) != 0 {
		t.Fatal("invalid motion module left a partial material in the cache")
	}
	src, dst := surface.Compile(), motion.Compile()
	vertex := dst.SelectLayout("Vertex")
	vertex.PushConstant = nil
	vertex.Layouts = slices.DeleteFunc(vertex.Layouts, func(l ShaderLayout) bool {
		return l.Source == "in" && l.Location >= baseVertexAttributeCount
	})
	for _, l := range src.SelectLayout("Vertex").Layouts {
		if l.Binding == 0 {
			vertex.Layouts = append(vertex.Layouts, l)
		}
	}
	save("motion", motion)
	mat, err := cache.Material("wind")
	if err != nil {
		t.Fatal(err)
	}
	v := mat.CreateInstance(nil).SelectRoot().motionVariant
	if v == nil || !v.motionTime || !v.motionView || !v.motionLight || len(shaders.pendingShaders) != 2 || !slices.Contains(mat.programShaders(), v.Shader) {
		t.Fatal("missing native companion or conservative motion inputs")
	}
	// A standalone shader edit must not sneak in an instance vertex input
	// even when it would fit within the old model-first layout.
	vertex.Layouts = append(vertex.Layouts, ShaderLayout{Source: "in", Location: 8, Type: "vec4", Count: 1, Set: -1, Binding: -1})
	bad := motion.Compile()
	if err := bad.validateInterface(); err != nil {
		t.Fatal(err)
	}
	if err := shaders.ValidateReload(bad); err == nil {
		t.Fatal("accepted motion reload with an unbound instance attribute")
	}
}
