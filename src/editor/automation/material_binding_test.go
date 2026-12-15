package automation

import (
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/project"
	"testing"
)

func TestMaterialResponseBinding(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	type Magic struct {
		Power float32
		Armed bool
	}
	o.Current.Bindings = project.ComponentBindings{codegen.GeneratedTypeFromValue("game.Magic", Magic{})}
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.material
  local d=m.create{preset="toon-glass"}
  m.patch{revision=d.revision,edits={
   {op="lighting.set",lighting={layer="layer.toon",axis="diffuse",stops={{position=0,color={0.1,0.2,0.3},mode="step"},{position=0.5,width=0.1,color={1,1,1},mode="smooth"}}}},
   {op="mask.set",mask={layer="layer.highlight",strokes={{points={{0.3,0.4},{0.5,0.5}},radius=0.1,hardness=0.2,strength=1,spacing=0.1}}}},
   {op="response.set",response={id="charge",type="float",tracks={{parameter="opacity",keys={{position=0,value={0.1}},{position=1,mode="linear",value={0.9}}}}}}}
  }}
  m.save{path="Content/Magic.material"}`)
	run(t, h, `local m=kaiju.material
 local e=kaiju.stage.current():create("cube",{name="Example"})
 e.components={["game.Magic"]={Power=50}}
 local d=m.open{path="Content/Magic.material"}
 assert(#d.source.lighting==1 and #d.source.masks==1 and #d.source.responses==1)
 m.apply{entity=e.id,path=d.path,revision=d.revision}`)
	const bind = `kaiju.material.bind{entity="Example",response="charge",component="game.Magic",field="Power",min=0,max=100}`
	run(t, h, bind)
	check := func(want bool) {
		t.Helper()
		if (len(o.Current.Stage.Entities[0].DataBinding) == 2) != want {
			t.Fatal("wrong binding count")
		}
	}
	check(true)
	run(t, h, `kaiju.history.undo()`)
	check(false)
	run(t, h, `kaiju.history.redo()`)
	check(true)
	studioMustFail(t, h, `kaiju.material.bind{entity="Example",response="charge",component="game.Magic",field="Armed"}`, "cannot drive")
	studioMustFail(t, h, bind+`;error("aborted")`, "aborted")
	run(t, h, `kaiju.material.bind{entity="Example",response="charge",remove=true}`)
	check(false)
}
