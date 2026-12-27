// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import "testing"

func TestMaterialRVTWorkflow(t *testing.T) {
	_, o := contentProject(t)
	for _, mode := range []string{"editor", "headless"} {
		h := Session(mode, o, Permissions{}).Handler()
		run(t, h, `local m = kaiju.material
local v=m.create{preset="metal"}
local p=m.patch{revision=v.revision,edits={
 {op="rvt.output"},
 {op="rvt.sample",id="soil"},
 {op="connect",source="soilColor",target="@output",pin="emission"},
 {op="connect",source="soilRoughness",target="@output",pin="roughness"}
}}
local doc=m.inspect().source.document
assert(doc.outputs.rvt_color==doc.outputs.color)
assert(doc.outputs.emission=="soilColor" and doc.outputs.roughness=="soilRoughness")
assert(not pcall(m.patch,{revision=p.revision,edits={{op="rvt.sample",id="soil"}}}))
assert(m.inspect().revision==p.revision)`)
	}
}
