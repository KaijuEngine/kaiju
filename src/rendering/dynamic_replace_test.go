// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/build"
)

func dynamicProgram(t *testing.T, migrated bool, labels ...string) *Material {
	t.Helper()
	sd := parameterShader(t).Compile()
	if migrated {
		sd = migratedProgram(t).Compile()
	}
	sd.SamplerLabels = labels
	makePass := func() *Material {
		return &Material{Id: "dynamic", Shader: NewShader(sd), shaderInfo: sd, renderPass: &RenderPass{}}
	}
	root := makePass()
	root.programConfig = &materialProgramConfig{}
	root.pickingVariant, root.selectionVariant = makePass(), makePass()
	root.shadowVariants[0], root.motionVariant = makePass(), makePass()
	for _, label := range labels {
		root.Textures = append(root.Textures, &Texture{Key: label})
	}
	return root
}

func TestDynamicProgramReplacement(t *testing.T) {
	queue := NewDrawings()
	root := dynamicProgram(t, false, "table", "atlas", "video", "paint")
	preview := &Texture{Key: "weight"}
	tex := slices.Clone(root.Textures)
	tex[3] = preview
	private := root.DynamicInstance(tex)
	detached := root.DynamicInstance(root.Textures)
	surface, err := private.NewInstance()
	if err != nil {
		t.Fatal(err)
	}
	queue.AddDrawing(Drawing{Material: private, Mesh: &Mesh{}, ShaderData: surface})
	var pick, outline *Material
	if build.Editor {
		var id, flags DrawInstance
		pick, id = surface.PickingInstance(12)
		outline, flags = surface.SetSelectionOutline(3)
		queue.AddDrawing(Drawing{Material: pick, Mesh: &Mesh{}, ShaderData: id, Layer: RenderLayerEditorPicking})
		queue.AddDrawing(Drawing{Material: outline, Mesh: &Mesh{}, ShaderData: flags})
	}
	queue.PreparePending(0)
	depth := lightTransformDrawingToDepth(&Drawing{Material: private}, 0, nil).Material
	motion := private.variantInstance(root.motionVariant, private.Textures)
	pending := root.DynamicInstance(root.Textures)
	second, err := pending.NewInstance()
	if err != nil {
		t.Fatal(err)
	}
	queue.AddDrawing(Drawing{Material: pending, Mesh: &Mesh{}, ShaderData: second})
	pair, release, err := queue.BindTexturePair(private, "table", "atlas")
	if err != nil {
		t.Fatal(err)
	}
	video, err := queue.BindTextureSlot(private, 2)
	if err != nil {
		t.Fatal(err)
	}
	table, atlas, frame := new(Texture), new(Texture), new(Texture)
	pair(table, atlas)
	video(frame)
	next := dynamicProgram(t, true, "table", "atlas", "video", "added", "paint")
	oldSize := surface.Size()
	plan, err := queue.planReplacement(root, next)
	if err != nil {
		t.Fatal(err)
	}
	if surface.Size() != oldSize || private.Shader != root.Shader || len(private.Textures) != 4 {
		t.Fatal("planning mutated live dynamic bindings")
	}
	plan.publish(&queue, &GPUDevice{}, root, next)
	queue.PreparePending(0)
	if surface.Size() == oldSize || second.Size() != surface.Size() || private.Shader != next.Shader ||
		pending.Shader != next.Shader || detached.Shader != next.Shader || private.SelectRoot().motionVariant != next.motionVariant {
		t.Fatal("stale shader or surface record")
	}
	if len(root.Instances) != 0 || !slices.Equal(pending.Textures, next.Textures) || !slices.Equal(detached.Textures, next.Textures) {
		t.Fatal("private instances were cached or failed to inherit new defaults")
	}
	passes := []*Material{private, depth, motion}
	if motion.SelectRoot() != next.motionVariant || motion.Shader != next.motionVariant.Shader {
		t.Fatal("motion pass retained the old shader")
	}
	if depth.SelectRoot() != next.shadowVariants[0] || depth.Shader != next.shadowVariants[0].Shader {
		t.Fatal("shadow pass retained the old shader")
	}
	if build.Editor {
		rebound, _ := surface.PickingInstance(27)
		if rebound != pick || pick.SelectRoot() != next.pickingVariant || surface.selection.material() != outline ||
			outline.SelectRoot() != next.selectionVariant {
			t.Fatal("stale picking or selection material")
		}
		passes = append(passes, pick, outline)
	}
	check := func(x, y, z *Texture) {
		t.Helper()
		for _, pass := range passes {
			if !slices.Equal(pass.Textures, []*Texture{x, y, z, next.Textures[3], preview}) {
				t.Fatal("pass lost a bound sampler or weight map", pass.Textures)
			}
		}
	}
	check(table, atlas, frame)
	pair(atlas, table)
	video(table)
	check(atlas, table, table)
	video(nil)
	release()
	check(next.Textures[0], next.Textures[1], next.Textures[2])
}

func TestDynamicProgramReplacementMaintainsOverrides(t *testing.T) {
	queue := NewDrawings()
	root := dynamicProgram(t, false, "paint", "video")
	paint, video := new(Texture), new(Texture)
	private := root.DynamicInstance([]*Texture{paint, video})
	reset, err := queue.BindTextureSlot(private, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.planReplacement(root, dynamicProgram(t, true, "other", "video")); err == nil {
		t.Fatal("removed a private preview weight texture")
	}
	reset(root.Textures[1])
	same := dynamicProgram(t, true, "paint", "video")
	same.Textures[0], same.Textures[1] = paint, video
	plan, err := queue.planReplacement(root, same)
	if err != nil {
		t.Fatal(err)
	}
	plan.publish(&queue, &GPUDevice{}, root, same)
	again := dynamicProgram(t, false, "extra", "video", "paint")
	plan, err = queue.planReplacement(root, again)
	if err != nil {
		t.Fatal(err)
	}
	plan.publish(&queue, &GPUDevice{}, root, again)
	reset(nil)
	if !slices.Equal(private.Textures, []*Texture{again.Textures[0], video, paint}) {
		t.Fatal("temporary default equality erased an explicit override")
	}
}

func TestDynamicProgramReplacementRejectsIncompatibleSlots(t *testing.T) {
	queue := NewDrawings()
	root := dynamicProgram(t, false, "table", "atlas", "video")
	private := root.DynamicInstance(root.Textures)
	bind, release, err := queue.BindTexturePair(private, "table", "atlas")
	if err != nil {
		t.Fatal(err)
	}
	slot, err := queue.BindTextureSlot(private, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, labels := range [][]string{{"atlas", "table", "video"}, {"table", "atlas"}, {"table", "atlas", "other"}} {
		next := dynamicProgram(t, true, labels...)
		if _, err := queue.planReplacement(root, next); err == nil || !strings.Contains(err.Error(), "dynamic sampler") {
			t.Fatal("expected bound sampler error", err)
		}
	}
	x, y, z := new(Texture), new(Texture), new(Texture)
	bind(x, y)
	slot(z)
	if private.Shader != root.Shader || !slices.Equal(private.Textures, []*Texture{x, y, z}) {
		t.Fatal("failed replacement damaged live bindings")
	}
	release()
	if _, err := queue.planReplacement(root, dynamicProgram(t, true, "atlas", "table", "video")); err != nil {
		t.Fatal("released pair blocked replacement", err)
	}
}
