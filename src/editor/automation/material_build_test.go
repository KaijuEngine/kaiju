package automation

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStudioBuildInspection(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `
 local m=kaiju.material
 for _,p in ipairs(m.library().presets) do
  local check=m.validate{preset=p.id}
  assert(check.valid and #check.diagnostics==0,p.id)
 end
 local p=m.profile{preset="pbr"}
 assert(p.instructions>0 and p.textureSamples==4 and p.uniformBytes>0)
 assert(p.stages.fragment.operations.sample==4 and #p.variants==2)
 assert(m.profile{preset="heat"}.stages.fragment.operations.scene_color>0)
 for _,backend in ipairs({"glsl","wgsl","mesh"}) do
  local c=m.compile{backend=backend,preset="unlit",stage="fragment"}
  assert(c.backend==backend and not c.stages.vertex)
  assert(#c.stages.fragment.code>20 and next(c.stages.fragment.lines))
 end
 assert(not pcall(m.compile,{preset="pbr",backend="bogus"}))
 assert(not pcall(m.compile,{preset="toon",stage="compute"}))
 assert(not pcall(m.compile,{preset="toon",pass="shadow"}))
 assert(not pcall(m.compile,{preset="toon",backend="wgsl",pass="picking"}))
 m.create{preset="toon"}
 m.patch{edits={{op="settings",settings={shadows=true}}}}
 assert(#m.profile().variants==3)
 local fragment=m.compile{}.stages.fragment.code
 for _,pass in ipairs({"picking","shadow"}) do
  local c=m.compile{pass=pass}
  assert(c.pass==pass and c.stages.fragment.code~=fragment and c.stages.vertex)
 end
 assert(not pcall(m.validate,{preset="pbr",bogus=true}))
 assert(not pcall(m.compile,{preset="toon",pass="motion"}))
 m.create{preset="water"}
 assert(not pcall(m.compile,{pass="motion"}))
 m.patch{edits={{op="settings",settings={blend="opaque"}}}}
 assert(m.validate().valid)
 local variants=m.profile().variants
 assert(variants[#variants]=="motion")
 local motion=m.compile{pass="motion"}
 assert(motion.pass=="motion" and string.find(motion.stages.vertex.code,"motionPoint"))
 assert(string.find(motion.stages.fragment.code,"motion.glsl",1,true))
 m.create{preset="toon-glass"}
 m.patch{edits={{op="settings",settings={shadows=true}}}}
 local v=m.validate()
 assert(not v.valid and v.diagnostics[1].path=="shadows")
 m.create{preset="unlit"}
 m.patch{edits={{op="set",id="baseMap",asset="missing-id"}}}
 v=m.validate()
 assert(not v.valid and v.diagnostics[1].path=="parameters/baseMap")`)
	// The read-only MCP endpoint must expose the same source and stage keys.
	raw, _ := json.Marshal(Args{"query": "material.compile", "params": Args{"preset": "unlit", "backend": "wgsl"}})
	r, err := h(t.Context(), "inspect", raw)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(r.Data)
	for _, key := range []string{"@fragment", "@vertex", "nodes/base", "revision"} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("missing %s in WGSL response: %s", key, data)
		}
	}
}

func TestStudioBuildSavedMotion(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.material
 m.create{preset="water"}
 m.patch{edits={{op="settings",settings={blend="masked"}}}}
 m.save{path="Content/Waves.material"}`)
	run(t, h, `local m=kaiju.material
 m.open{path="Content/Waves.material"}
 assert(m.profile{}.cost.cookedBytes.motion>0)`)
}

func TestStudioBlendRoundTrip(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.material
 m.create{preset="unlit"}
 m.patch{edits={{op="settings",settings={blend="additive",twoSided=true}}}}
 assert(m.validate().valid)
 m.save{path="Content/Glow.material"}`)
	const open = `local m=kaiju.material
 local s=m.open{path="Content/Glow.material"}.source
 `
	const check = `assert(s.blend=="additive" and s.twoSided)
 assert(string.find(m.compile{}.stages.fragment.code,"KAIJU_ADDITIVE"))
 `
	run(t, h, open+check+`
 m.patch{edits={{op="settings",settings={blend="transparent",twoSided=false}}}}
 m.save{}`)
	run(t, h, open+`
 assert(s.blend=="transparent" and not s.twoSided)
 assert(string.find(m.compile{}.stages.fragment.code,"#define OIT"))
 m.patch{edits={{op="settings",settings={blend="additive",twoSided=true,shadows=true}}}}
 assert(not m.validate().valid)
 m.patch{edits={{op="settings",settings={shadows=false}}}}
 m.save{}`)
	run(t, h, open+check)
}

func TestStudioBuildDiagnosticOrigins(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local m=kaiju.material
 local d=m.create{preset="unlit"}
 local source=d.source
 assert(m.validate{source=source}.valid)
 source.routes={{target="missing",pin=0,position={2,3}}}
 assert(not m.validate{source=source}.valid and not pcall(m.create,{source=source}))
 source.routes=nil
 table.insert(source.document.nodes,{id="broken",op="add",args={"unknown","other"}})
 local v=m.validate{source=source}
 assert(not v.valid and string.find(v.diagnostics[1].path,"broken") and #v.diagnostics[1].message>0)
 assert(not pcall(m.validate,{source=source,preset="toon"}))
 assert(m.validate().valid and m.inspect().revision==d.revision)`)
}
