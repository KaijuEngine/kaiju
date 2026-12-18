package automation

import (
	"encoding/json"
	"os"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func Test2DCameraPassEdits(t *testing.T) {
	// The editor adapter is exercised in the live rendering2d test.
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local r=kaiju.render
 r.configure{post={exposure=.75,bloom=.15,passes={{id="a",effect="blur",disabled=true}}}}
 local p=r.settings().effective.post.passes
 for _,effect in ipairs({"grade","bloom","vignette","filmGrain","pixelate","transition"}) do
     table.insert(p,{id=effect,effect=effect})
 end
 r.configure{post={passes=p}}
 local saved=r.settings().effective.post
 local stack=saved.passes
 assert(#stack==7 and stack[1].disabled and stack[1].id=="a")
 assert(stack[2].params.contrast==1 and stack[3].params.radius==5)
 stack[7].params.progress=.6
 stack[7].params.wipe=1
 stack[7].params.angle=90
 stack[6],stack[5]=stack[5],stack[6]
 r.configure{post={passes=stack}}
 local after=r.settings().effective.post
 assert(after.exposure==.75 and math.abs(after.bloom-.15)<.001)
 assert(after.passes[6].effect=="filmGrain" and after.passes[5].effect=="pixelate")
 assert(after.passes[7].params.angle==90 and after.passes[1].disabled)`)
	for _, invalid := range []string{"transition", "grade", "vignette", "bloom"} {
		raw, _ := json.Marshal(Args{"script": "kaiju.render.configure{post={passes={{id='x',effect='" + invalid + "',params={progress=2}}}}}"})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatal("accepted invalid " + invalid)
		}
	}
	run(t, h, `assert(#kaiju.render.settings().effective.post.passes==7)`)
}

func TestCameraPassExample(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	script, err := os.ReadFile("../../../docs/examples/automation/camera_passes.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, `kaiju.render.configure{post={passes={{id="artist",effect="sharpen"}}}}`)
	run(t, h, string(script))
	run(t, h, string(script))
	run(t, h, `
local p=kaiju.render.settings().effective.post.passes
assert(#p==3 and p[1].id=="artist" and p[2].effect=="lensDistortion" and p[3].effect=="filmGrain")
kaiju.render.configure{post={bypassPasses=true}}
local post=kaiju.render.settings().effective.post
assert(post.bypassPasses and #post.passes==3)`)
}

func TestCameraPassAuthoring(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `
local catalog=kaiju.render.camera_passes{}
assert(catalog.limit>=2 and catalog.effects[1].controls[1].key=="amount")
kaiju.render.configure{post={exposure=1.25,passes={
 {id="glass",effect="lensDistortion",params={amount=-.2}},
 {id="noise",effect="filmGrain",disabled=true,params={rate=0,seed=27}}}}}
kaiju.render.configure{post={bloom=.3}}
local post=kaiju.render.settings().effective.post
assert(#post.passes==2 and post.passes[1].params.zoom==1 and post.passes[2].params.rate==0)
kaiju.render.save{}`)
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h = Session("headless", &Offline{Current: d}, Permissions{}).Handler()
	for _, bad := range []string{
		`{id="a",effect="unspecified"}`,
		`{id="a",effect="filmGrain",params={rate=-1}}`,
		`{id="a",effect="filmGrain",params={bogus=0}}`,
		`{id="a",effect="filmGrain"},{id="a",effect="blur"}`,
		`{id="a",effect="blur",typo=true}`,
	} {
		raw, _ := json.Marshal(Args{"script": "kaiju.render.configure{post={passes={" + bad + "}}}"})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatal(bad)
		}
	}
	run(t, h, `
local post=kaiju.render.settings().effective.post
assert(post.exposure==1.25 and post.passes[2].disabled and post.passes[2].params.seed==27)
local p=post.passes
p[2].disabled=false
kaiju.render.configure{post={passes={p[2],p[1]}}}
local reordered=kaiju.render.settings().effective.post
assert(reordered.passes[1].id=="noise" and not reordered.passes[1].disabled)
kaiju.render.configure{post={passes={}}}
local clean=kaiju.render.settings().effective.post
assert(clean.exposure==1.25 and (not clean.passes or #clean.passes==0))`)
}
