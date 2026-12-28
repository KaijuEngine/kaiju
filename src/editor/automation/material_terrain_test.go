package automation

import "testing"

func TestMaterialTerrainChannelWorkflow(t *testing.T) {
	_, o := contentProject(t)
	for _, mode := range []string{"editor", "headless"} {
		h := Session(mode, o, Permissions{}).Handler()
		run(t, h, `local m, t = kaiju.material, kaiju.terrain
local d=t.create{name="Ridges", columns=2, rows=2}
t.patch{revision=d.revision,edits={{op="settings",textureChannels="Soil, Gravel, Grass, Moss, Snow, Wetness"}}}
local c=m.library().terrainChannels
assert(#c==6 and c[1].name=="Soil" and c[6].name=="Wetness")
assert(c[6].texture=="atlas1" and c[6].component=="y")
assert(#m.library{query="wetness"}.terrainChannels==1)
local v=m.create{preset="terrain-weights"}
local patch=m.patch{revision=v.revision,edits={{op="terrain.sample",source="Wetness",id="riverWet"},
 {op="connect",source="riverWet",target="roughness",pin="weight"}}}
local found=false
for _,node in ipairs(m.inspect().source.document.nodes) do
  if node.id=="roughness" then found=node.args[3]=="riverWet" end
end
assert(found)
assert(not pcall(m.patch,{revision=patch.revision,edits={{op="terrain.sample",source="unknown",id="bad"}}}))
assert(m.inspect().revision==patch.revision)`)
	}
}
