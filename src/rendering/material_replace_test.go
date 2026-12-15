// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

func TestMaterialSlotReplacement(t *testing.T) {
	makeMat := func(slots []string, textures ...*Texture) *Material {
		return &Material{shaderInfo: ShaderDataCompiled{SamplerLabels: slots}, Textures: textures}
	}
	red, blue, green := &Texture{Key: "red"}, &Texture{Key: "blue"}, &Texture{Key: "green"}
	m := makeMat([]string{"a", "b"}, red, blue)
	a := m.CreateInstance([]*Texture{green, blue})
	b := m.CreateInstance([]*Texture{green, red})
	c := m.CreateInstance([]*Texture{red, blue})
	m.adoptProgram(makeMat([]string{"b", "c", "a"}, red, red, green))
	if !slices.Equal(a.Textures, []*Texture{red, red, green}) || m.CreateInstance(m.Textures) != c {
		t.Fatal("reordering lost named slots or collapsed inherited slots into overrides")
	}
	m.adoptProgram(makeMat([]string{"a"}, blue))
	if len(m.Instances) != 2 || len(m.aliases) != 1 || c.Textures[0] != blue {
		t.Fatal("removing b should coalesce two live texture sets")
	}
	m.adoptProgram(makeMat([]string{"a", "d"}, red, blue))
	for _, inst := range []*Material{a, b} {
		if !slices.Equal(inst.Textures, []*Texture{green, blue}) {
			t.Fatal("subsequent reload orphaned a live texture binding")
		}
	}
	if !slices.Equal(c.Textures, []*Texture{red, blue}) {
		t.Fatal("inherited texture stopped following default")
	}
}

func TestMaterialReplacementQueue(t *testing.T) {
	queue := NewDrawings()
	mesh := &Mesh{}
	root := &Material{Id: "material", Shader: NewShader(parameterShader(t).Compile()), renderPass: &RenderPass{}, programConfig: &materialProgramConfig{}}
	root.pickingVariant = &Material{renderPass: &RenderPass{}}
	mat := root.CreateInstance(nil)
	first, _ := mat.NewInstance()
	second, _ := mat.NewInstance()
	if err := first.SetFloat("charge", .65); err != nil {
		t.Fatal(err)
	}
	queue.AddDrawing(Drawing{Mesh: mesh, Material: mat, ShaderData: first, SkipShadows: true, Sort: 17})
	var pick DrawInstance
	if build.Editor {
		var pm *Material
		pm, pick = first.PickingInstance(89)
		queue.AddDrawing(Drawing{Mesh: mesh, Material: pm, ShaderData: pick, Layer: RenderLayerEditorPicking})
	}
	queue.PreparePending(0)
	queue.AddDrawing(Drawing{Mesh: mesh, Material: mat, ShaderData: second})
	next := &Material{Id: root.Id, Shader: NewShader(migratedProgram(t).Compile()), renderPass: &RenderPass{}, programConfig: &materialProgramConfig{}}
	before := first.Size()
	if build.Editor {
		if _, err := queue.planReplacement(root, next); err == nil || first.Size() != before || len(queue.backDraws) != 1 {
			t.Fatal("lost live picking variant or partially migrated on failure")
		}
		next.pickingVariant = &Material{renderPass: root.pickingVariant.renderPass}
	}
	plan, err := queue.planReplacement(root, next)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.migrate) != 2 || first.Size() != before || len(queue.backDraws) != 1 {
		t.Fatal("planning changed live records or missed pending drawing")
	}
	plan.publish(&queue, &GPUDevice{}, root, next)
	queue.PreparePending(0)
	if first.Size() == before || first.Size() != second.Size() || mat.Shader != next.Shader || first.IsDestroyed() {
		t.Fatal("invalid surface migration")
	}
	expectParameter(t, first, "charge", matrix.Float(.65))
	expectParameter(t, second, "charge", matrix.Float(.5))
	pass, ok := queue.findRenderPassGroup(next.renderPass)
	if !ok || len(pass.draws) != 1 || len(pass.draws[0].instanceGroups) != 2 {
		t.Fatal("did not preserve skip shadows")
	}
	for _, g := range pass.draws[0].instanceGroups {
		if g.instanceSize != first.Size() || g.skipShadows != (g.sort == 17) {
			t.Fatal("incorrect group metadata")
		}
	}
	if build.Editor {
		p := pick.(*materialPickingInstance)
		p.DataPointer()
		if p.Size() != first.Size()+4 || p.record[len(p.record)-1] != 89 || first.picking.SelectRoot() != root.pickingVariant {
			t.Fatal("incorrect picking record after resize")
		}
	}
}

func TestMaterialExchangeRejectsCollision(t *testing.T) {
	cache, _ := materialCacheForTest()
	shaders := cache.device.Painter.caches.ShaderCache()
	a := NewShader(parameterShader(t).Compile())
	b := NewShader(migratedProgram(t).Compile())
	shaders.AddShader(a)
	if err := shaders.exchangeProgram(nil, []*Shader{b}, func() { t.Fatal("unexpected publication") }); err == nil || shaders.shaders[a.data.Name] != a || len(shaders.pendingShaders) != 1 {
		t.Fatal("collision changed an unrelated live shader")
	}
}
