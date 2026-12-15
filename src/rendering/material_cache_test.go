package rendering

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"kaijuengine.com/engine/assets"
)

// Exercise real material JSON, shader validation, dependency loading and cache
// publication without requiring a driver. GPU creation remains pending.
type materialCacheFixture struct {
	RenderCaches
	shaders *ShaderCache
}

func (c materialCacheFixture) ShaderCache() *ShaderCache { return c.shaders }

type materialCacheDB struct {
	*assets.MockDatabase
	reads atomic.Int64
}

func (d *materialCacheDB) ReadText(key string) (string, error) {
	if key == "main" {
		d.reads.Add(1)
	}
	return d.MockDatabase.ReadText(key)
}

func materialCacheForTest() (*MaterialCache, *materialCacheDB) {
	db := &materialCacheDB{MockDatabase: assets.NewMockDB(map[string][]byte{
		"main":   []byte(`{"Shader":"shader","RenderPass":"pass","ShaderPipeline":"pipe","PrepassMaterial":"depth","ViewModeOverrides":{"unlit":"depth","wire":"main"}}`),
		"depth":  []byte(`{"Shader":"shader","RenderPass":"pass","ShaderPipeline":"pipe"}`),
		"shader": []byte(`{"Name":"material-test"}`),
		"pass":   []byte(`{"Name":"opaque"}`),
		"pipe":   []byte(`{"Name":"material-test-pipeline"}`),
	})}
	device := &GPUDevice{}
	shaders := NewShaderCache(device, db)
	device.Painter.caches = materialCacheFixture{shaders: &shaders}
	device.LogicalDevice.renderPassCache = map[string]*RenderPass{"opaque": {construction: RenderPassDataCompiled{Name: "opaque"}}}
	cache := NewMaterialCache(device, db)
	return &cache, db
}

func TestMaterialCacheConcurrentLoadAndNestedReplace(t *testing.T) {
	c, db := materialCacheForTest()
	// Simulate the driver callback. A nested call would deadlock on the real
	// thread if loading held a cache lock or dispatched recursively.
	var dispatched atomic.Bool
	c.SetDeviceCall(func(call func(*GPUDevice)) {
		if !dispatched.CompareAndSwap(false, true) {
			t.Fatal("nested dispatch")
		}
		defer dispatched.Store(false)
		call(c.device)
	})
	m, err := c.Material("main")
	if err != nil {
		t.Fatal(err)
	}
	pre := m.PrepassMaterial.Value()
	if pre == nil || m.RenderViewModeOverride(RenderViewModeUnlit) != pre || m.RenderViewModeOverride(RenderViewModeWireframe) != m {
		t.Fatal("unresolved dependencies")
	}
	inst := m.CreateInstance(nil)
	before := inst.Shader
	db.AddFile("pipe", []byte(`{"Name":"material-test-pipeline","DepthStencil":{"DepthWriteEnable":true}}`))
	if err := c.ReplaceMaterial("main"); err != nil {
		t.Fatal(err)
	}
	if m.CreateInstance(nil) != inst || m.Shader == before || inst.Shader != m.Shader || pre.Shader != before ||
		!inst.pipelineInfo.DepthStencil.DepthWriteEnable || pre.Shader.pipelineInfo.DepthStencil.DepthWriteEnable ||
		m.RenderViewModeOverride(RenderViewModeWireframe) != m || inst.PrepassMaterial.Value().SelectRoot() != pre {
		t.Fatal("replacement did not preserve identity and isolate pipeline state")
	}
	db.AddFile("pipe", []byte("{"))
	if err := c.ReplaceMaterial("main"); err == nil || m.Shader != inst.Shader || m.CreateInstance(nil) != inst {
		t.Fatal("malformed replacement damaged existing material")
	}
	c.SetDeviceCall(nil)
	db.AddFile("pipe", []byte("{}"))
	db.reads.Store(0)
	c.RemoveMaterial("main")
	var wg sync.WaitGroup
	var results [64]*Material
	for i := range results {
		wg.Go(func() {
			mat, err := c.Material("main")
			if err != nil {
				t.Error(err)
			}
			results[i] = mat
		})
	}
	wg.Wait()
	for _, mat := range results {
		if mat == nil || mat != results[0] {
			t.Fatal("concurrent loads returned different roots")
		}
	}
	if db.reads.Load() != 1 {
		t.Fatalf("read main %d times", db.reads.Load())
	}
}

func TestMaterialCacheCyclesAndUnavailableDevice(t *testing.T) {
	c, db := materialCacheForTest()
	db.AddFile("depth", []byte(`{"ViewModeOverrides":{"wire":"main"}}`))
	if _, err := c.Material("main"); err == nil || !strings.Contains(err.Error(), "main -> depth -> main") {
		t.Fatalf("missing cycle diagnostic: %v", err)
	}
	if len(c.materials) != 0 {
		t.Fatal("published a cyclic dependency")
	}
	db.AddFile("main", []byte(`{"PrepassMaterial":"main"}`))
	if _, err := c.Material("main"); err == nil || !strings.Contains(err.Error(), "main -> main") {
		t.Fatalf("missing self-cycle diagnostic: %v", err)
	}
	c.SetDeviceCall(func(func(*GPUDevice)) {})
	if _, err := c.Material("main"); err == nil {
		t.Fatal("no render callback reported success")
	}
}

func TestMaterialCachePreservesOverridesAcrossReload(t *testing.T) {
	for _, n := range []int{2, materialKeyTextures + 3} {
		defaults := make([]*Texture, n)
		for i := range defaults {
			defaults[i] = &Texture{Key: "original"}
		}
		m := &Material{Id: "a", Textures: defaults}
		inherited := m.CreateInstance(defaults)
		custom := slices.Clone(defaults)
		custom[0], custom[n-1] = &Texture{Key: "override"}, &Texture{Key: "override"}
		override := m.CreateInstance(custom)
		// Both reference the exact same values after the first reload. The
		// explicit override must survive the second change independently.
		for _, name := range []string{"converged", "changed"} {
			next := slices.Clone(custom)
			if name == "changed" {
				for i := range next {
					next[i] = &Texture{Key: name}
				}
			}
			if err := m.replaceDefinition(&Material{Id: m.Id, Textures: next, IsLit: true}); err != nil {
				t.Fatal(err)
			}
			if m.CreateInstance(next) != inherited || !slices.Equal(inherited.Textures, next) ||
				override.Textures[0] != custom[0] || override.Textures[n-1] != custom[n-1] ||
				!slices.Equal(override.Textures[1:n-1], next[1:n-1]) || !override.IsLit {
				t.Fatalf("lost slot ownership at %s (%d slots)", name, n)
			}
		}
		if m.CreateInstance(override.Textures) != override || len(m.Instances) != 2 {
			t.Fatal("stale instance key")
		}
		before := m.Textures
		if err := m.replaceDefinition(&Material{renderPass: &RenderPass{}}); err == nil || !slices.Equal(before, m.Textures) {
			t.Fatal("incompatible pass changed the definition")
		}
	}
}

func TestMaterialPipelineIdentityAndOwnership(t *testing.T) {
	cache := NewShaderCache(nil, nil)
	info := ShaderDataCompiled{Name: "test", modules: &materialModules{vertex: []byte{1}}}
	pass, second := &RenderPass{}, &RenderPass{}
	opts := ShaderPipelineDataCompiled{Name: "same", ColorBlendAttachments: []ShaderPipelineColorBlendAttachmentsCompiled{{}}}
	makeShader := func(p *RenderPass) *Shader {
		s, err := cache.pipelineShader(info, p, opts)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := makeShader(pass)
	if a != makeShader(pass) || a == makeShader(second) || a.renderPass.Value() != pass {
		t.Fatal("pass aliased or duplicate pipeline")
	}
	opts.ColorBlendAttachments[0].BlendEnable = true
	b := makeShader(pass)
	if b == a || a.pipelineInfo.ColorBlendAttachments[0].BlendEnable || len(cache.pendingShaders) != 3 {
		t.Fatal("pipeline state aliased or originally cached state mutated")
	}
	other := info
	other.modules = &materialModules{vertex: []byte{2}}
	if _, err := cache.pipelineShader(other, second, opts); err == nil {
		t.Fatal("conflicting inline module accepted")
	}
	root := &Material{Shader: a, renderPass: pass}
	child := root.CreateInstance(nil)
	child.Destroy(nil)
	if root.renderPass != pass || root.Shader != a || a.renderPass.Value() != pass || root.CreateInstance(nil) == child {
		t.Fatal("instance tore down borrowed resources")
	}
	if root.RenderViewModeOverrideCompatible(&Material{Shader: a, renderPass: second}) {
		t.Fatal("view override accepted an incompatible pass")
	}
	cache.Destroy()
	if len(cache.pendingShaders)+len(cache.variants) != 0 {
		t.Fatal("cache leaked pipeline references")
	}
}

func TestMaterialCacheRegisterProgramTransaction(t *testing.T) {
	cache := NewShaderCache(nil, nil)
	surface := ShaderDataCompiled{Name: "material/frost", modules: &materialModules{vertex: []byte{1}}}
	depth := ShaderDataCompiled{Name: "material/frost/shadow", modules: &materialModules{vertex: []byte{2}}}
	target := func(data ShaderDataCompiled) *Material {
		return &Material{Shader: NewShader(data), renderPass: &RenderPass{}}
	}
	shadow := target(depth)
	if _, err := cache.pipelineShader(depth, shadow.renderPass, shadow.pipelineInfo); err != nil {
		t.Fatal(err)
	}
	bad := depth
	bad.modules = &materialModules{vertex: []byte{3}}
	root := target(surface)
	root.shadowVariants[0] = target(bad)
	if err := cache.registerProgram(root); err == nil || len(cache.pendingShaders) != 1 || len(cache.variants[surface.Name]) != 0 {
		t.Fatal("shadow collision left a partial surface registration")
	}
	root.shadowVariants[0], root.shadowVariants[1] = shadow, target(depth)
	if err := cache.registerProgram(root); err != nil {
		t.Fatal(err)
	}
	if cache.pendingShaders[0] != shadow.Shader || len(cache.pendingShaders) != 3 || root.shadowVariants[1].Shader == shadow.Shader {
		t.Fatal("expected one surface and two per-pass depth pipelines")
	}
}

func TestMaterialCacheVariantReloadAtomic(t *testing.T) {
	cache := NewShaderCache(nil, assets.NewMockDB(nil))
	data := customProperties(t)
	data.Properties[1].ID = "intensity"
	data.Properties[1].Parameter = true
	first, second := &RenderPass{}, &RenderPass{}
	first.construction.SubpassDescriptions = []RenderPassSubpassDescriptionCompiled{{}}
	second.construction.SubpassDescriptions = []RenderPassSubpassDescriptionCompiled{{}}
	build := func(pass *RenderPass) *Shader {
		shader, err := cache.pipelineShader(data.Compile(), pass, ShaderPipelineDataCompiled{})
		if err != nil {
			t.Fatal(err)
		}
		return shader
	}
	a, b := build(first), build(second)
	next := data.Compile()
	next.Properties[1].Default[0] = 0.75
	invalid := next
	invalid.Properties = cloneProperties(next.Properties)
	invalid.Properties[1].ID = "newID"
	if err := cache.ReloadShaders(next, invalid); err == nil || a.data.Properties[1].Default[0] == 0.75 {
		t.Fatal("partially published incompatible parameter ABI")
	}
	if err := cache.ReloadShaders(next); err != nil {
		t.Fatal(err)
	}
	if a.data.Properties[1].Default[0] != 0.75 || b.data.Properties[1].Default[0] != 0.75 || len(cache.pendingShaders) != 2 {
		t.Fatal("reload did not update both pending targets once")
	}
	second.construction.SubpassDescriptions = nil
	if err := cache.ValidateReload(next); err == nil {
		t.Fatal("only validated the first target")
	}
	second.construction.SubpassDescriptions = first.construction.SubpassDescriptions
	cache.pendingShaders = nil
	a.RenderId.graphicsPipeline.Handle = testReadyMeshID().vertexBuffer.Handle
	b.RenderId = a.RenderId
	update := data.Compile()
	update.Vertex = "missing.spv"
	if err := cache.replaceCompatible([]ShaderDataCompiled{update}); err == nil || a.data.Vertex == "missing.spv" || !a.RenderId.IsValid() || !b.RenderId.IsValid() {
		t.Fatal("synchronous reload failed to report or roll back a bad vertex shader")
	}
	if err := cache.ReloadShaders(update); err != nil {
		t.Fatal(err)
	}
	cache.CreatePending()
	if !a.RenderId.IsValid() || !b.RenderId.IsValid() || a.data.Vertex == "missing.spv" || b.data.Vertex == "missing.spv" ||
		a.data.Properties[1].Default[0] != 0.75 || b.data.Properties[1].Default[0] != 0.75 {
		t.Fatal("failed driver reload destroyed live targets")
	}
}

func TestMaterialPassTransparency(t *testing.T) {
	pass := &RenderPass{}
	mat := &Material{Id: "A7B6C", renderPass: pass}
	pass.construction.Name = "transparent"
	if !mat.IsTransparent() {
		t.Fatal("missed transparent UUID material")
	}
	pass.construction.Name = "opaque"
	mat.Id = "named_transparent"
	if mat.IsTransparent() {
		t.Fatal("name overrode render pass")
	}
	mat.Id = "A7B6C"
	pass.construction.Name = "custom"
	mat.pipelineInfo.ColorBlendAttachments = []ShaderPipelineColorBlendAttachmentsCompiled{{BlendEnable: true}}
	if !mat.IsTransparent() {
		t.Fatal("ignored custom pipeline")
	}
}

func BenchmarkMaterialCacheHit(b *testing.B) {
	cache, _ := materialCacheForTest()
	want, err := cache.Material("main")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		got, err := cache.Material("main")
		if err != nil || got != want {
			b.Fatal("cache miss")
		}
	}
}
