package rendering

import (
	"math"
	"testing"
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

func TestProgramBatchTextureAndCasterIdentity(t *testing.T) {
	sd := parameterShader(t).Compile()
	sd.SamplerLabels = []string{"base"}
	m := &Material{Id: "cloth", Shader: NewShader(sd), shaderInfo: sd, Textures: []*Texture{{Key: "base"}}, renderPass: &RenderPass{}}
	other := &Texture{Key: "changed"}
	override, err := m.WithTexture("base", other)
	if err != nil {
		t.Fatal(err)
	}
	if x, err := m.WithTexture("base", other); err != nil || override != x || m.Textures[0] == other {
		t.Fatal("texture override changed definition or missed cache")
	}
	if _, err := m.WithTexture("missing", other); err == nil {
		t.Fatal("accepted unknown slot")
	}
	draws := NewDrawings()
	mesh := &Mesh{}
	var first *PropertyDrawInstance
	for i := range 1024 {
		d, err := m.NewInstance()
		if err != nil {
			t.Fatal(err)
		}
		if err := d.SetFloat("charge", matrix.Float(i)); err != nil {
			t.Fatal(err)
		}
		mat := m
		if i%2 == 0 {
			mat = override
		}
		if i == 0 {
			first = d
		}
		draws.AddDrawing(Drawing{Mesh: mesh, Material: mat, ShaderData: d})
	}
	draws.PreparePending(0)
	groups := draws.renderPassGroups[0].draws[0].instanceGroups
	if len(groups) != 2 || len(groups[0].Instances) != 512 || len(groups[1].Instances) != 512 || groups[0].MaterialInstance.Textures[0] != other || groups[1].MaterialInstance.Textures[0] == other {
		t.Fatal("parameter edits split batches or root draw used another draw's texture")
	}
	for i := range MaxCascades {
		m.shadowVariants[i] = &Material{}
		shadow := lightTransformDrawingToDepth(&Drawing{Material: override, ShaderData: first}, uint8(i), nil)
		if shadow.Material.SelectRoot() != m.shadowVariants[i] || shadow.Material.Textures[0] != other || shadow.ShaderData != first || !shadow.SkipShadows {
			t.Fatal("shadow did not reuse original coverage, pose and parameters")
		}
	}
}

func TestProgramPickingFollowsParameters(t *testing.T) {
	if !build.Editor {
		t.Skip("editor picking")
	}
	sd := parameterShader(t).Compile()
	m := &Material{Shader: NewShader(sd), pickingVariant: &Material{}, selectionVariant: &Material{}, Textures: []*Texture{{Key: "opacity"}}}
	d, err := m.NewInstance()
	if err != nil {
		t.Fatal(err)
	}
	draw := Drawing{Material: m, ShaderData: d, Mesh: &Mesh{}}
	queue := NewDrawings()
	queue.AddDrawings([]Drawing{draw})
	variant, pick := d.PickingInstance(88)
	if variant == nil || variant.SelectRoot() != m.pickingVariant || variant.Textures[0] != m.Textures[0] || pick.Size() != d.Size()+4 {
		t.Fatal("missing pick record")
	}
	if err := d.SetFloat("charge", .7); err != nil {
		t.Fatal(err)
	}
	words := unsafe.Slice((*uint32)(pick.DataPointer()), pick.Size()/4)
	if words[len(words)-1] != 88 || math.Float32frombits(words[16]) != .7 {
		t.Fatal("pick ID or inherited parameter changed")
	}
	selection, outline := d.SetSelectionOutline(0x40000101)
	if selection == nil || selection.SelectRoot() != m.selectionVariant || selection.Textures[0] != m.Textures[0] {
		t.Fatal("outline did not use the surface's coverage textures")
	}
	d.SetSelectionOutline(0)
	d.Deactivate()
	d.Activate()
	if outline.Base().isActive() || !pick.Base().isActive() {
		t.Fatal("reactivation changed selection or disabled picking")
	}
	if _, extra := d.SetSelectionOutline(0x40000201); extra != nil || !outline.Base().isActive() {
		t.Fatal("reselection did not reuse the outline")
	}
	mask := unsafe.Slice((*uint32)(outline.DataPointer()), outline.Size()/4)
	if mask[len(mask)-1] != 0x40000201 || words[len(words)-1] != 88 || mask[16] != words[16] {
		t.Fatal("outline group, picking ID and surface parameters must remain independent")
	}
	d.Destroy()
	if !pick.IsDestroyed() || !outline.IsDestroyed() {
		t.Fatal("selection outlived object")
	}
}
