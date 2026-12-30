// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering/gpu_enums"
)

func TestWebOpaqueShader(t *testing.T) {
	key := webPipelineKey{shader: &Shader{}, pass: "opaque", test: true, write: true, topology: gpu_enums.PrimitiveTopologyTriangleList}
	key.shader.data.Name = "material/test"
	mesh := materials.MeshCode{Vertex: "    let vertexPosition = meshPosition; let vertexUV = meshUV;"}
	code := webLinkMesh(mesh, 80, 0, false, false, true, 0)
	if !webReusableShader(key, code) {
		t.Fatal("expected a rigid generated material to qualify")
	}
	for _, change := range []func(*webPipelineKey){
		func(k *webPipelineKey) { k.pass = "shadow" },
		func(k *webPipelineKey) { k.blend = true },
		func(k *webPipelineKey) { k.storage = 1 },
		func(k *webPipelineKey) { k.geometryDebug = true },
		func(k *webPipelineKey) { k.test = false },
		func(k *webPipelineKey) { k.write = false },
		func(k *webPipelineKey) { k.shader = &Shader{} },
	} {
		k := key
		change(&k)
		if webReusableShader(k, code) {
			t.Errorf("unsafe pipeline accepted: %+v", k)
		}
	}
	for name, src := range map[string]string{
		"custom":  "custom code",
		"clock":   code + "\nfn time()->f32 { return g[17].w; }",
		"skinned": webLinkMesh(mesh, 80, 0, false, true, true, 0),
	} {
		if webReusableShader(key, src) {
			t.Errorf("accepted %s shader", name)
		}
	}
	key.shader.data.samplesScene = true
	if webReusableShader(key, code) {
		t.Fatal("accepted scene sampling")
	}
}

func TestWebOpaqueInputs(t *testing.T) {
	const globals = 892 * 16
	b := &webGPU{bindingFrame: 1, arena: []webUpload{{data: make([]byte, globals+64)}}}
	b.draws.frame = 1
	p := webPass{b: b, width: 1280, height: 720, view: &RenderViewFrame{View: new(RenderView)}, globals: webRange{size: globals}, lightGrid: webRange{offset: globals, size: 64}}
	p.startBatch()
	k := webBindingKey{pipeline: &webPipeline{reusable: true}, localDepth: &webTexture{}, sky: &webSkyBuffer{}, probes: &webProbeBuffer{}}
	k.shadows[0], k.textures[0] = &webTexture{}, &webTexture{}
	root := new(webMesh)
	block := new(webGeometryBuffer)
	page := &geometryPage{block: &geometryBlock{native: block}}
	ranges := []geometryRange{{page: page, first: 3, count: 6, instances: 2}}
	instances := make([]byte, 80)
	var bg [4]float32
	record := func() {
		p.beginOpaque(bg)
		if p.cache == nil {
			t.Fatal("unexpected bypass")
		}
		p.recordOpaque(k, root, instances, nil, 300000, 1, 0)
		p.recordOpaque(k, root, instances, ranges, 6, 2, 0)
	}
	c := &b.opaque
	record()
	p.finishOpaque()
	if c.saved || c.last.triangles != 100004 {
		t.Fatal("first frame must only collect candidates")
	}
	check := func(name string, want bool) {
		t.Helper()
		b.bindingFrame++
		record()
		if c.next.equal(&c.last) != want {
			t.Errorf("incorrect match after changing %s", name)
		}
		c.last, c.next = c.next, c.last
		p.cache = nil
	}
	b.arena[0].data[17*16+12]++
	k.instances.offset += 256
	check("only time and arena offsets", true)
	b.arena[0].data[17*16+11]++
	check("global before clock", false)
	b.arena[0].data[18*16]++
	check("global after clock", false)
	b.arena[0].data[globals]++
	check("light grid", false)
	bg[0]++
	check("background", false)
	b.reversedZ = true
	check("depth convention", false)
	p.width++
	check("resolution", false)
	instances[0]++
	check("instance transform", false)
	p.push[1]++
	check("push data", false)
	k.linear++
	check("sampler", false)
	k.textures[0].revision++
	check("texture", false)
	k.shadows[0].revision++
	check("directional shadow", false)
	k.localDepth.revision++
	check("local shadow", false)
	k.sky.revision++
	check("sky", false)
	k.probes = new(webProbeBuffer)
	check("probe field", false)
	root.revision++
	check("mesh update", false)
	block.mesh.revision++
	check("detail upload", false)
	ranges[0].first++
	check("geometry selection", false)
	p.view.View = new(RenderView)
	check("view", false)
	check("no further change", true)
	b.bindingFrame++
	b.arena[0].data[0]++
	p.beginOpaque(bg)
	if p.cache != nil {
		t.Fatal("recorded a moving camera")
	}
	b.bindingFrame++
	p.beginOpaque(bg)
	if p.cache == nil {
		t.Fatal("did not resume after camera stopped")
	}
	k.textures[0].renderTarget(b.bindingFrame)
	p.recordOpaque(k, root, instances, nil, 300000, 1, 0)
	if p.cache != nil || c.saved {
		t.Fatal("tracked a target without a stable preceding draw")
	}
	c.retire(b.bindingFrame + 1)
	if c.last.view != nil || c.next.view != nil || c.frame != 0 {
		t.Fatal("retained unused scene")
	}
}

func TestWebOpaqueTargetRevision(t *testing.T) {
	b := &webGPU{bindingFrame: 1, arena: []webUpload{{data: make([]byte, 892*16)}}}
	p := webPass{b: b, view: &RenderViewFrame{View: new(RenderView)}, globals: webRange{size: 892 * 16}}
	tex, mesh := new(webTexture), new(webMesh)
	k := webBindingKey{pipeline: &webPipeline{reusable: true}}
	k.textures[0] = tex
	tex.renderTarget(1)
	c := &b.afterTarget
	collect := func(frame uint64) {
		b.bindingFrame = frame
		p.trackOpaque(c, [4]float32{})
		p.recordOpaque(k, mesh, nil, nil, 300000, 1, 0)
	}
	collect(1)
	c.last, c.next = c.next, c.last
	collect(2)
	if !c.next.equal(&c.last) {
		t.Fatal("dormant target changed")
	}
	tex.renderTarget(3)
	collect(3)
	if c.next.equal(&c.last) {
		t.Fatal("redrawn target reused stale pixels")
	}
	// A main-view miss skips the second snapshot for that frame.
	c.retire(4)
	if c.last.view != nil || c.next.view != nil {
		t.Fatal("dependent snapshot outlived its prefix")
	}
}
