// Copyright (c) 2015-present Brent Farris. MIT License.

package automation

import (
	"os"
	"testing"
)

func TestBakedGIExample(t *testing.T) {
	script, err := os.ReadFile("../../../docs/examples/automation/baked_gi.lua")
	if err != nil {
		t.Fatal(err)
	}
	_, o := contentProject(t)
	session := Session("headless", o, Permissions{Save: true})
	defer session.Shutdown()
	h := session.Handler()
	run(t, h, `local s=kaiju.stage.current()
s:create("cube",{name="Floor",scale=vec3(4,0.25,4)})
s:create("light",{name="Lamp",position=vec3(0,2,0),
    fields={Type=1,BakeMode="baked",Range=4}})
s:create("giVolume",{name="Entrance",position=vec3(0,1,0),
    fields={Mode="density",Size=vec3(2,2,2),Spacing=0.5,Enabled=true}})
s:create("cube",{name="Door",position=vec3(0,1,1),
    components={giContribution={Mode="dynamic"}}})
s:save("ProbeRoom")`)
	run(t, h, `local r=kaiju.render
r.configure{stage=true,platform="",bakedGI={enabled=true,backend="cpu",debug="coverage"}}
local info=r.gi_inspect{platform="",layout=true,offset=0,limit=50}
assert(info.layout.probes>0 and info.layout.bytes>info.layout.archiveBytes)
assert(r.gi_bake{platform="",preview=true}.preview)`)
	run(t, h, string(script))
	reopened := Session("headless", o, Permissions{})
	defer reopened.Shutdown()
	run(t, reopened.Handler(), `local r=kaiju.render.gi_inspect{platform="android",layout=true}
assert(r.current and not r.preview and r.backend=="cpu" and r.layout.regions>=2)
assert(r.bytes==r.layout.archiveBytes and r.layout.bytes<=8*1024*1024)
assert(r.entities==2 and r.classifications[2].mode=="dynamic")
local sample=kaiju.render.gi_inspect{entity=r.classifications[1].id}.instance
assert(sample.sample=="first triangle center" and sample.opacity==1 and sample.albedo[1]~=nil)`)
}
