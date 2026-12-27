package automation

import (
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestTerrainWaterStudioRoundTrip(t *testing.T) {
	studioSDK(t)
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.material
 m.create{preset="terrain-water"}
 assert(m.validate().valid)
 local f=m.profile().stages.fragment.operations
 assert(f.vertex_color and f.time and f.fresnel and f.noise==4)
 assert(m.compile{}.stages.fragment.code:find("#define OIT"))
 m.save{path="Content/River.material"}`)
	const open = `local m=kaiju.material
 local s=m.open{path="Content/River.material"}.source
 assert(s.pbr and s.blend=="transparent" and s.document.outputs.normal_map)
 local speed
 for _,p in ipairs(s.document.parameters) do
   if p.id=="current" then speed=p.default[1] end
 end
 `
	run(t, h, open+`assert(speed==1)
 m.patch{edits={{op="set",id="current",value=-1.5}}}
 m.save{}`)
	run(t, h, open+`assert(speed==-1.5)
 m.patch{edits={{op="set",id="current",value=1}}}
 m.save{}`)
	run(t, h, open+`assert(speed==1 and m.validate().valid)`)
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	report, err := d.ValidateProject(t.Context())
	if err != nil || !report.Valid || report.Materials != 1 || report.EditableMaterials != 1 {
		t.Fatalf("saved water graph validation: %+v %v", report, err)
	}
}
