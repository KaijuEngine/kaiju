// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"os"
	"strings"
	"testing"
)

func TestMaterialQualityCommands(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	const master = "Content/Toon.material"
	const open = `local m=kaiju.material; local d=m.open{path="Content/Toon.material"}; `
	run(t, h, `local m=kaiju.material
 m.create{preset="toon-glass"}
 m.budget{profile="Mobile",budget={instructions=2}}
 assert(m.quality{profile="Mobile"}.budget.instructions==2)
 local p=m.profile{profile="Mobile"}
 assert(p.cost.warnings and p.cost.wires and p.cost.instanceBytes>64)
 m.save{path="Content/Toon.material"}`)
	const candidate = `local r=m.optimize{profile="Mobile",recipe={kind="optional",layers={"layer.highlight"}}}
 assert(r.before.instructions>r.after.instructions and m.validate().valid)
 `
	run(t, Session("headless", o, Permissions{}).Handler(), open+`local r=m.optimize{profile="Mobile"}
	assert(r.recipe.kind=="optional" and r.before.instructions>r.after.instructions and m.validate().valid)
	assert(m.quality{}.recipe.layers[1]==r.recipe.layers[1])
	m.optimize{restore=true}
	assert(m.profile{}.cost.instructions==r.before.instructions)`)
	studioMustFail(t, Session("headless", o, Permissions{}).Handler(), open+candidate+`m.publish{path="Content/Low.material"}`, "save permission")
	studioMustFail(t, h, open+candidate+`m.save{}`, "material.publish")
	run(t, h, open+candidate+`m.publish{path="Content/Low.material",revision=r.revision}`)
	run(t, h, open+`m.approve{profile="Mobile",asset="Content/Low.material"};m.save{}`)
	saved, _, _, err := o.Current.OpenStudio(master)
	if err != nil || saved.Quality == nil || saved.Quality.Approved["Mobile"].Asset == "" {
		t.Fatal("missing approval", err)
	}
	run(t, h, open+`local p=m.profile{};assert(p.cost.cookedBytes.surface>0 and p.cost.cookedBytes.picking>0)
 m.patch{edits={{op="set",id="tint",value={.2,.1,.4}}}}
 assert(not pcall(m.approve,{profile="Mobile",asset="Content/Low.material"}))`)
	studioMustFail(t, h, open+`m.optimize{recipe={kind="optional",layers={"layer.highlight"}},revision="stale"}`, "revision")
}

func TestMaterialPublishPNG(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("requires KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	result := run(t, h, `local m=kaiju.material
 m.create{name="Bake"}
 m.patch{edits={{op="node.add",node={id="coords",op="uv"}},{op="node.add",node={id="u",op="x",args={"coords"}}},{op="node.add",node={id="val",op="color",args={"u","u","u"}}},{op="connect",target="@output",pin="color",source="val"}}}
 m.bake{recipe={kind="uv",node="val",width=17,height=7}}
 assert(m.validate().valid)
 m.publish{path="Content/Baked.material"}`)
	action := result.Data.(Args)["action"].(Args)
	id := action["id"].(string)
	state, _, _, err := o.Current.OpenStudio(id)
	if err != nil || len(state.Quality.Dependencies) != 1 {
		t.Fatal("wrong dependency list", err)
	}
	for dep := range state.Quality.Dependencies {
		cc, err := o.Current.Cache.Read(dep)
		if err != nil || !strings.HasSuffix(cc.Path, ".png") {
			t.Fatal(cc, err)
		}
	}
	run(t, h, `local m=kaiju.material;m.open{path="Content/Baked.material"};assert(m.validate().valid);m.bake{restore=true};assert(m.profile().textureSamples==0)`)
}
