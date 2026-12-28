package rendering

import (
	"runtime"
	"testing"
	"weak"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/assets"
)

func TestRetiredPanelAttachmentsAreNotCached(t *testing.T) {
	root := &Material{Id: assets.MaterialDefinitionCSSPanel}
	other := &Texture{Key: "logo"}
	shared := root.CreateInstance([]*Texture{other})
	for range 16 {
		tex := &Texture{Key: renderTargetTextureKey("preview", RenderTargetOutputColor)}
		if root.CreateInstance([]*Texture{tex}).Textures[0] != tex {
			t.Fatal("wrong preview attachment")
		}
	}
	if len(root.Instances) != 1 || shared != root.CreateInstance([]*Texture{other}) {
		t.Fatal("expected only the ordinary image to be shared")
	}
}

func TestDynamicTexturePair(t *testing.T) {
	var draws Drawings
	table, atlas := &Texture{Key: "table"}, &Texture{Key: "atlas"}
	root := &Material{Textures: []*Texture{table, atlas}}
	root.shaderInfo.SamplerLabels = []string{"table", "atlas"}
	inst := root.DynamicInstance(root.Textures)
	if _, _, err := draws.BindTexturePair(inst, "atlas", "table"); err == nil {
		t.Fatal("reversed slots accepted")
	}
	bind, release, err := draws.BindTexturePair(inst, "table", "atlas")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := draws.BindTextureSlot(inst, 1); err == nil {
		t.Fatal("atlas claimed twice")
	}
	x, y := &Texture{}, &Texture{}
	bind(x, y)
	if inst.Textures[0] != x || inst.Textures[1] != y || root.Textures[0] != table || root.Textures[1] != atlas {
		t.Fatal("pair leaked")
	}
	release()
	single, err := draws.BindTextureSlot(inst, 0)
	if err != nil {
		t.Fatal(err)
	}
	single(y)
	release()
	bind(x, x)
	if inst.Textures[0] != y || inst.Textures[1] != atlas {
		t.Fatal("retired pair damaged new owner")
	}
}

func TestDynamicTextureSlot(t *testing.T) {
	original, other := new(Texture), new(Texture)
	pre := new(Material)
	root := &Material{Textures: []*Texture{original, other}, PrepassMaterial: weak.Make(pre)}
	root.shadowVariants[0] = new(Material)
	private := root.DynamicInstance(root.Textures)
	neighbor := root.DynamicInstance(root.Textures)
	depth := lightTransformDrawingToDepth(&Drawing{Material: private}, 0, nil)
	var draws Drawings
	for _, bad := range []int{-1, 2} {
		if _, err := draws.BindTextureSlot(private, bad); err == nil {
			t.Fatal("accepted invalid slot", bad)
		}
	}
	if _, err := draws.BindTextureSlot(root, 0); err == nil {
		t.Fatal("accepted root material")
	}
	bind, err := draws.BindTextureSlot(private, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := draws.BindTextureSlot(private, 1); err == nil {
		t.Fatal("accepted conflicting slot")
	}
	for _, tex := range []*Texture{new(Texture), new(Texture), nil} {
		bind(tex)
		if tex == nil {
			tex = other
		}
		for _, material := range []*Material{private, depth.Material, private.PrepassMaterial.Value()} {
			if material.Textures[1] != tex || material.Textures[0] != original {
				t.Fatal("stale material variant")
			}
		}
		if neighbor.Textures[1] != other || root.Textures[1] != other || len(root.Instances) > 0 || len(pre.Instances) > 0 || len(root.shadowVariants[0].Instances) > 0 {
			t.Fatal("private slot leaked into a shared material")
		}
	}
	runtime.KeepAlive(root)
	runtime.KeepAlive(pre)
}

func TestDynamicTextureSlotProgram(t *testing.T) {
	sd := parameterShader(t).Compile()
	sd.SamplerLabels = []string{"base"}
	root := &Material{
		Shader: NewShader(sd), shaderInfo: sd, renderPass: &RenderPass{}, programConfig: &materialProgramConfig{},
		pickingVariant: &Material{}, selectionVariant: &Material{},
	}
	draws := NewDrawings()
	defaults := []*Texture{{Key: "base"}}
	if _, err := draws.BindTextureSlot(root.DynamicInstance(defaults), 0); err == nil {
		t.Fatal("fallback treated as program slot")
	}
	root.Textures = defaults
	private := root.DynamicInstance(defaults)
	surface, err := private.NewInstance()
	if err != nil {
		t.Fatal(err)
	}
	if err := surface.SetFloat("charge", .5); err != nil {
		t.Fatal(err)
	}
	draws.AddDrawing(Drawing{Material: private, Mesh: &Mesh{}, ShaderData: surface})
	draws.PreparePending(0)
	bind, err := draws.BindTextureSlot(private, 0)
	if err != nil {
		t.Fatal(err)
	}
	frame := &Texture{Key: "frame"}
	bind(frame)
	g := &draws.renderPassGroups[0].draws[0].instanceGroups[0]
	if g.MaterialInstance.Textures[0] != frame || root.Textures[0] == frame {
		t.Fatal("material program did not pick up private frame")
	}
	if build.Editor {
		pick, _ := surface.PickingInstance(1)
		outline, record := surface.SetSelectionOutline(1)
		if pick.Textures[0] != frame || outline.Textures[0] != frame || record.(*materialPickingInstance).material() != outline {
			t.Fatal("program variants lost private texture table")
		}
		bind(nil)
		if pick.Textures[0] != defaults[0] || outline.Textures[0] != defaults[0] {
			t.Fatal("variants retained a retired frame")
		}
	}
	runtime.KeepAlive(root)
}
