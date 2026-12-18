package automation

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestSpriteMaterialOverrides(t *testing.T) {
	studioSDK(t)
	o := tileAuthoringFixture(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	const open = `local s=kaiju.stage.current()
local a=kaiju.sprite.open{id="Content/Stone.sprite"}
local mat=kaiju.material.open{path="Content/Wipe.material"}.id
`
	run(t, h, `local m=kaiju.material
m.create{preset="sprite-wipe"}
m.patch{edits={{op="set",id="progress",value=0.75}}}
m.save{path="Content/Wipe.material"}`)
	run(t, h, `local a=kaiju.sprite.open{id="Content/Stone.sprite"}
kaiju.sprite.save{id=a.id,revision=a.revision,layers={
  {id="front",name="Front",region="block",visible=true,opacity=1,tint={1,1,1,1}},
  {id="back",name="Back",region="block",visible=false,opacity=1,tint={1,1,1,1}}
}}`)
	bad := open + `s:create("sprite",{fields={Sprite=a.id,Material=mat,`
	studioMustFail(t, h, bad+`MaterialParameters={["$parts"]={back={oops=1}}}}})`, "unknown shader property")
	studioMustFail(t, h, bad+`MaterialResponses={missing=1}}})`, "unknown material response")
	studioMustFail(t, h, bad+`MaterialParameters={tint={0,1}}}})`, "expects vec3")
	studioMustFail(t, h, bad+`MaterialParameters={spriteLayer=1}}})`, "sorting layer")
	studioMustFail(t, h, bad+`MaterialParameters="null"}})`, "JSON object")
	studioMustFail(t, h, open+`local g=s:create("grid")
s:create("tileLayer",{parent=g.id,fields={Tileset=a.id,Material=mat,MaterialResponses={["$parts"]={absent={fade=0.9}}}}})`, "unknown material part")
	run(t, h, open+`s:create("sprite",{name="Card",fields={Sprite=a.id,Material=mat,
    MaterialParameters={tint={1,0,0},["$parts"]={front={tint={0,1,0}}}},
    MaterialResponses={fade=0.5,["$parts"]={back={fade=0.75}}}}})
local g=s:create("grid",{name="Board"})
s:create("tileLayer",{name="Tiles",parent=g.id,fields={Tileset=a.id,Material=mat,
 MaterialResponses={["$parts"]={stone={fade=0.25}}}}})
kaiju.stage.paint_tiles{id="Tiles",tile="stone",path={{x=0,y=0}}}
s:save("MaterialTest")`)
	doc, err := authoring.Open(o.Current.Files.Name(), "MaterialTest")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	report, err := doc.ValidateProject(t.Context())
	if err != nil || !report.Valid || report.Materials != 1 || report.EditableMaterials != 1 {
		t.Fatal(err, report)
	}
	read := func(path string, v any) {
		t.Helper()
		raw, err := doc.Files.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, v); err != nil {
			t.Fatal(err)
		}
	}
	var sheet visual2d.SpriteDocument
	var mat rendering.MaterialData
	read("Content/Stone.sprite", &sheet)
	read("Content/Wipe.material", &mat)
	s, err := doc.SpriteSettings(doc.Stage.Entities[0].DataBinding[0])
	if err != nil {
		t.Fatal(err)
	}
	overrides, err := s.Overrides(sheet)
	if err != nil {
		t.Fatal(err)
	}
	shader := rendering.NewShader(mat.Program.Surface.Shader.Compile())
	for _, tt := range []struct {
		id      string
		tint    matrix.Color
		opacity float32
	}{
		{"front", matrix.ColorGreen(), .5}, {"back", matrix.ColorRed(), .25}, {"", matrix.ColorRed(), .5},
	} {
		draw := shader.NewPropertyDrawInstance()
		if err := overrides.Apply(draw, tt.id); err != nil {
			t.Fatal(err)
		}
		tint, _ := draw.Property("tint")
		opacity, _ := draw.Property("opacity")
		progress, _ := draw.Property("progress")
		if tint != tt.tint || opacity != tt.opacity || progress != float32(.75) {
			t.Fatal(tt.id, tint, opacity, progress)
		}
	}
}
