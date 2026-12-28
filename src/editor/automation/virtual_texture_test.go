package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"testing"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/rendering"
)

func streamingTestProject(t *testing.T) (string, *Offline) {
	t.Helper()
	root, o := contentProject(t)
	d := o.Current
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 205, 87))); err != nil {
		t.Fatal(err)
	}
	if err := d.Files.WriteFile("Content/stone.1001.png", b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Files.WriteFile("Content/stone.1013.png", b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	const manifest = `{"id":"root","files":{"stone.1001.png":{"id":"stone","tags":["keep"]},"stone.1013.png":{"id":"other"}}}`
	if err := d.Files.WriteFile("Content/.kaiju.json", []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Cache.Build(d.Files); err != nil {
		t.Fatal(err)
	}
	return root, o
}

func TestVirtualTextureSessions(t *testing.T) {
	for _, session := range []string{"headless", "editor"} {
		root, o := streamingTestProject(t)
		denied := Session(session, o, Permissions{}).Handler()
		h := Session(session, o, Permissions{Save: true}).Handler()
		const save = `kaiju.assets.set_virtual_texture{id="stone",mode="srgb"}`
		studioMustFail(t, denied, save, "permission")
		studioMustFail(t, h, save+`; error("abort")`, "abort")
		studioMustFail(t, h, `kaiju.assets.set_virtual_texture{id="stone",mode="bad"}`, "invalid streaming virtual texture")
		studioMustFail(t, h, `kaiju.assets.set_virtual_texture{id="stone",mode="linear",size=42}`, "provide only")
		run(t, denied, `assert(kaiju.assets.get("stone").virtualTexture=="off")`)
		run(t, h, save)
		d, err := authoring.Open(root, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		h = Session(session, &Offline{Current: d}, Permissions{Save: true}).Handler()
		run(t, h, `local a=kaiju.assets.get("stone")
  assert(a.virtualTexture=="srgb" and a.tags[1]=="keep")
  assert(kaiju.texture.meta{id=a.id}.virtualTexture=="srgb")
  assert(a.udimAvailable and not a.udim)
  kaiju.assets.set_virtual_texture{id=a.id,mode="udim-srgb"}`)
		run(t, h, `local s=kaiju.texture.meta{id="stone"}.udim
  assert(s.columns==3 and s.rows==2 and s.tiles[2]==1013 and s.width==615 and s.height==174)
  assert(kaiju.assets.get("other").virtualTexture=="off")
  kaiju.assets.set_virtual_texture{id="stone",mode="off"}`)
		run(t, h, `assert(kaiju.texture.meta{path="Content/stone.1001.png"}.virtualTexture=="off")`)
		studioMustFail(t, h, `kaiju.assets.set_virtual_texture{id="other",mode="udim-linear"}`, "1001")
	}
}

func TestVirtualTextureUpdatesSavedStudioProgram(t *testing.T) {
	studioSDK(t)
	_, o := streamingTestProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	const file = "Content/Look.material"
	saved := run(t, h, `local m=kaiju.material
 local d=m.create{preset="pbr"}
 local p=m.patch{revision=d.revision,edits={{op="set",id="baseMap",asset="stone"}}}
 m.save{path="Content/Look.material",revision=p.revision}`).Data.(Args)["action"].(Args)
	for _, mode := range []string{"srgb", "udim-srgb", "off"} {
		action := run(t, h, `kaiju.assets.set_virtual_texture{id="stone",mode="`+mode+`"}`).Data.(Args)["action"].(Args)
		ids := action["updatedMaterials"].([]string)
		if len(ids) != 1 || ids[0] != saved["id"] {
			t.Fatal(action, saved)
		}
		raw, err := o.Current.Files.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var data rendering.MaterialData
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		if err := data.ValidateProgram(); err != nil {
			t.Fatal(err)
		}
		if data.Program == nil || (len(data.Program.VirtualTextures) == 1) != (mode != "off") {
			t.Fatal("expected streaming binding only when enabled", mode)
		}
		if mode == "udim-srgb" {
			binding := data.Program.VirtualTextures[0]
			if binding.UDIMCols != 3 || binding.UDIMRows != 2 || binding.Width != 615 || binding.Height != 174 {
				t.Fatal(binding)
			}
		}
		graph, err := ms.ReadSource(raw)
		if err != nil || ms.Revision(graph) != saved["revision"] {
			t.Fatal("artist graph changed", err)
		}
	}
}
