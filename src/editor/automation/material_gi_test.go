// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"testing"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
)

func TestGIMaterialStudioRoundTrip(t *testing.T) {
	studioSDK(t)
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, o := contentProject(t)
			h := Session(mode, o, Permissions{Save: true}).Handler()
			run(t, h, `local m=kaiju.material
			m.create{preset="metal"}
			m.patch{edits={
				{op="bake.output"},
				{op="node.add",node={id="fixtureGlow",op="const",type="color",value={3,0.5,1}}},
				{op="connect",target="@output",pin="bake_emission",source="fixtureGlow"}
			}}
			assert(m.validate().valid)
			m.save{path="Content/GI.material"}`)
			run(t, h, `local m=kaiju.material
			m.open{path="Content/GI.material"}
			assert(m.inspect().bakeOutput.valid)
			local g=m.inspect().source.document
			assert(g.outputs.bake_emission=="fixtureGlow" and g.outputs.bake_albedo==g.outputs.color)`)
			e := stages.EntityDescription{Name: "Test", Material: "Content/GI.material"}
			before, warnings, err := o.Current.ResolveGIMaterial(e, false)
			if err != nil || len(warnings) != 0 || before.Emission != (matrix.Vec3{3, .5, 1}) {
				t.Fatalf("bake %+v %v %v", before, warnings, err)
			}
			tinted := e
			tinted.ShaderData = []stages.EntityDescriptionShaderDataField{
				{Name: "tint", Value: []any{0., 0., 0., 1.}},
				{Name: "metallic", Value: .32},
			}
			other, _, err := o.Current.ResolveGIMaterial(tinted, false)
			// The instance override passes through a float32 shader property.
			wantMetallic := matrix.Float(float32(.32))
			if err != nil || other.DependencyHash == before.DependencyHash || other.Emission != before.Emission || other.Color == before.Color || other.Metallic != wantMetallic {
				t.Fatalf("instance values %+v, original %+v, err %v", other, before, err)
			}
			run(t, h, `local m=kaiju.material
			m.open{path="Content/GI.material"}
			m.patch{edits={{op="disconnect",target="@output",pin="bake_emission"}}}
			m.save{}`)
			run(t, h, `local m=kaiju.material
			m.open{path="Content/GI.material"}
			assert(not m.inspect().source.document.outputs.bake_emission)`)
			after, _, err := o.Current.ResolveGIMaterial(e, false)
			if err != nil || after.Emission == before.Emission || after.DependencyHash == before.DependencyHash {
				t.Fatal("restoring emission did not invalidate the bake", err)
			}
		})
	}
}

func TestGIMaterialDynamicOutput(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.material
		m.create{preset="metal"}
		m.patch{edits={
			{op="node.add",node={id="clock",op="time"}},
			{op="node.add",node={id="heat",op="color",args={"clock","clock","clock"}}},
			{op="connect",target="@output",pin="emission",source="heat"}
		}}
		local info=m.inspect().bakeOutput
		assert(not info.valid and info.diagnostic:find("bake_time"))
		m.save{path="Content/Fire.material"}`)
	e := stages.EntityDescription{Name: "Brazier", Material: "Content/Fire.material"}
	if _, _, err := o.Current.ResolveGIMaterial(e, false); err == nil {
		t.Fatal("production accepted unresolved time")
	}
	if _, warnings, err := o.Current.ResolveGIMaterial(e, true); err != nil || len(warnings) != 1 {
		t.Fatalf("preview %v %v", warnings, err)
	}
	run(t, h, `local m=kaiju.material
		m.open{path="Content/Fire.material"}
		m.patch{edits={
			{op="node.add",node={id="sampleClock",op="const",type="float",value={1.25}}},
			{op="connect",target="@output",pin="bake_time",source="sampleClock"}
		}}
		assert(m.inspect().bakeOutput.valid)
		m.save{}`)
	mat, _, err := o.Current.ResolveGIMaterial(e, false)
	if err != nil || mat.Emission != (matrix.Vec3{1.25, 1.25, 1.25}) {
		t.Fatalf("snapshot %+v %v", mat, err)
	}
}
