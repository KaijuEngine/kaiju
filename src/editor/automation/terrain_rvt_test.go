package automation

import "testing"

func TestRuntimeVirtualTextureTerrainSettings(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
 local d=t.create{name="Meadow",width=4,depth=4,columns=2,rows=2}
 local function patch(edit) d=t.patch{revision=d.revision,edits={edit}} end
 patch{op="settings",runtimeVirtualTexture="primary",additionalVirtualTextures={"second","third"}}
 assert(t.inspect().additionalVirtualTextures[2]=="third")
 patch{op="profile",action="add",name="Linked"}
 local ok=pcall(t.patch,{revision=d.revision,edits={{op="settings",additionalVirtualTextures={"x","y","z","extra"}}}})
 assert(not ok and t.inspect().revision==d.revision)
 patch{op="settings",runtimeVirtualTexture=""}
 assert(t.inspect().runtimeVirtualTexture=="" and t.inspect().additionalVirtualTextures[1]=="")
 patch{op="profile",action="load",name="Linked"}
 assert(t.inspect().runtimeVirtualTexture=="primary" and t.inspect().additionalVirtualTextures[1]=="second")
 `)
}
