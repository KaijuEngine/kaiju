package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
)

func TestVFXLibrary(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	sample, err := os.ReadFile("../../../docs/examples/automation/vfx-library.lua")
	if err != nil {
		t.Fatal(err)
	}
	if len(run(t, h, string(sample)).PNG) == 0 {
		t.Fatal("missing preset contact sheet")
	}
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"vfx.library"}`)); err != nil {
		t.Fatal(err)
	}
	run(t, h, `
 local f=kaiju.vfx
 local lib=f.library()
 assert(#lib.textures>0 and lib.textures[1].id and #lib.recipes>0)
 local found=false
 for _,p in ipairs(lib.presets) do
   assert(p.previewTime>0 and p.category and p.description)
   if p.id=="magma-vent" then
     found=true
     local d=f.create{preset=p.id}
     assert(d.name==p.name and d.new and #d.layers>1)
     f.patch{set={name="Ember fountain"}}
     f.save{path="Content/Fountain.vfx"}
   end
 end
 assert(found)`)
	run(t, h, `
 local f=kaiju.vfx
 assert(f.open{path="Content/Fountain.vfx"}.name=="Ember fountain")
 assert(f.source():find("builtin/vfx/flame_turbulent",1,true))
 assert(f.create{preset="magma-vent"}.name=="Magma Vent")`)
}

func TestVFXCinematic(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, project := contentProject(t)
			h := Session(mode, project, Permissions{}).Handler()
			run(t, h, `
 local f=kaiju.vfx
 f.create{recipe="builtin/campfire"}
 f.patch{layer="Smoke",set={qualityPriority="background",appearance={cinematic={lighting="lit",volume=true,density=2}}}}
 f.patch{layer="Smoke",set={appearance={cinematic={flow={0,-1},shadow=0.5}}}}
 local smoke=f.inspect{layer="Smoke"}.layer
 assert(smoke.qualityPriority=="background")
 local c=smoke.appearance.cinematic
 assert(c.lighting=="lit" and c.volume and c.density==2 and c.flow[2]==-1 and c.shadow==0.5)`)
		})
	}
}

type liveEffectPreview struct {
	Adapter
	name string
	opts Args
}

func (p *liveEffectPreview) Invoke(_ context.Context, name string, opts Args) (any, error) {
	p.name, p.opts = name, opts
	return true, nil
}

func TestVFXLiveRenderSettings(t *testing.T) {
	_, project := contentProject(t)
	p := &liveEffectPreview{Adapter: project}
	h := Session("editor", p, Permissions{}).Handler()
	run(t, h, `local f=kaiju.vfx
 f.create{preset="solar-wind"}
 f.patch{layer="Polar jets",set={qualityPriority="critical"}}
 assert(f.inspect{layer="Polar jets"}.layer.qualityPriority=="critical")
 f.preview{resolution="adaptive",overdraw=true,qualityPercent=50}`)
	if p.name != "vfx.preview" || p.opts["resolution"] != "adaptive" || p.opts["overdraw"] != true || p.opts["data"] == nil || p.opts["qualityPercent"] != int64(50) {
		t.Fatal("missing live preview settings")
	}
	run(t, h, `kaiju.vfx.seek{time=1,overdraw=false}`)
	if p.name != "vfx.preview" || p.opts["resolution"] != nil || p.opts["overdraw"] != false || p.opts["data"] != nil || p.opts["qualityPercent"] != nil {
		t.Fatal("seek must forward false and preserve omitted settings")
	}
}

func TestVFXSession(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	server := httptest.NewServer(mcp.HTTPHandler("fx", h))
	defer server.Close()
	client := mcp.Client(server.URL+"/mcp", "fx")
	sample, err := os.ReadFile("../../../docs/examples/automation/vfx.lua")
	if err != nil {
		t.Fatal(err)
	}
	sheet := run(t, client, string(sample))
	cfg, err := png.DecodeConfig(bytes.NewReader(sheet.PNG))
	if err != nil || cfg.Width != 960 || cfg.Height != 540 {
		t.Fatal("bad sheet", cfg, err)
	}
	run(t, client, `
 local f=kaiju.vfx
 assert(kaiju.supports('vfx') and not kaiju.supports('vfx.live'))
 assert(#f.schema()>100)
 local original=f.current()
 assert(original.name=='Twin halos' and #original.layers==3 and original.time==0.8)
 f.patch{set={markers={release=1.1}},revision=original.revision}
 assert(f.inspect().markers.release==1.1)
 f.patch{layer='Echo',set={appearance={emission=4}}}
 f.variation{name='Late'}`)
	run(t, client, `
 local f=kaiju.vfx
 assert(#f.variations()==1 and f.current().markers.release==0.6)
 assert(f.inspect{variation="Late",layer="Echo"}.layer.appearance.emission==4)
 assert(f.profile{time=1,variation="Late"}.ticks==61)
 assert(f.source{}~=f.source{variation="Late"})`)
	capture := func(a Args) []byte {
		a["target"] = "vfx"
		a["time"] = 0.8
		raw, _ := json.Marshal(a)
		r, e := client(t.Context(), "capture", raw)
		if e != nil {
			t.Fatal(e)
		}
		return r.PNG
	}
	original, late := capture(Args{}), capture(Args{"variation": "Late"})
	if bytes.Equal(original, late) {
		t.Fatal("variation didn't change the image")
	}
	run(t, client, `kaiju.vfx.preview{variation="Late"}`)
	if !bytes.Equal(late, capture(Args{})) {
		t.Fatal("preview changed seeded sample")
	}
	run(t, client, `kaiju.vfx.discard{name="Late"}`)
	run(t, client, `local f=kaiju.vfx;assert(#f.variations()==0);f.current();f.save{path="Content/Twin.vfx"}`)
	run(t, client, `local f=kaiju.vfx;assert(f.current().id~="");f.patch{set={seed=42}};f.save{}`)
	run(t, client, `assert(kaiju.vfx.inspect{path="Content/Twin.vfx"}.seed==42)`)
	run(t, client, `local f=kaiju.vfx; f.open{path='Content/Twin.vfx'}; f.remove{layer='Charge'};f.save{}`)
	reopened, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	read := Session("headless", &Offline{Current: reopened}, Permissions{}).Handler()
	run(t, read, `local f=kaiju.vfx
 local x=f.inspect{path="Content/Twin.vfx"}
 assert(#x.layers==2 and x.markers.release==1.1 and x.id~="")
 assert(f.profile{id=x.id,time=1.2}.live>0)
 assert(f.source{id=x.id}:find("builtin/shockwave",1,true))`)
	if _, err := os.Stat(filepath.Join(root, "Content/Twin.vfx")); err != nil {
		t.Fatal(err)
	}
}

func TestVFXMovingSource(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `
 local f=kaiju.vfx
 f.create{source={version=1,name="Trail",layers={{
   name="Distance",capacity=64,ratePerUnit=10,lifetime={2,2},
   appearance={shape="glow",color={"#ffffff"},size={0.16}}
 }}}}
 assert(f.profile{time=1}.live==0)
 assert(f.profile{time=1,moving=true}.live==15)
 f.preview{time=1,moving=true}`)
	moving := run(t, h, `
 local f=kaiju.vfx
 assert(f.current().moving)
 f.preview{time=1}
 kaiju.render.capture{target="vfx",width=128,height=128}`).PNG
	still := run(t, h, `
 assert(kaiju.vfx.current().moving)
 kaiju.render.capture{target="vfx",width=128,height=128,moving=false}`).PNG
	if len(moving) == 0 || len(still) == 0 || bytes.Equal(moving, still) {
		t.Fatal("capture override failed to isolate the stationary preview")
	}
	run(t, h, `
 local f=kaiju.vfx
 assert(f.current().moving)
 f.preview{time=1,moving=false}`)
	reset := run(t, h, `
 assert(kaiju.vfx.current().moving==false)
 kaiju.render.capture{target="vfx",width=128,height=128}`).PNG
	if !bytes.Equal(still, reset) {
		t.Fatal("reset retained source motion")
	}
}

func TestVFXBakeSurface(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, project := contentProject(t)
			h := Session(mode, project, Permissions{}).Handler()
			run(t, h, `
 local f=kaiju.vfx
 local draft=f.create{recipe='builtin/sparks'}
 local made=f.bake_surface{layer='Sparks', mesh='cube', revision=draft.revision}
 assert(made.triangleCount==12 and made.revision~=draft.revision and made.layer==nil)
 f.patch{layer='Sparks',set={emission={normalSpeed=2}}}
 local e=f.inspect{layer='Sparks'}.layer.emission
 assert(e.shape=='surface' and #e.triangles==36 and e.normalSpeed==2)
 assert(f.profile{time=0.4}.live>0)
 f.patch{layer='Sparks',set={emission={shape='disk',triangles={}, normalSpeed=0}}}
 assert(f.inspect{layer='Sparks'}.layer.emission.shape=='disk')`)
		})
	}
}

func TestVFXCollisionEvents(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	sample, err := os.ReadFile("../../../docs/examples/automation/vfx-events.lua")
	if err != nil {
		t.Fatal(err)
	}
	if result := run(t, h, string(sample)); len(result.PNG) == 0 {
		t.Fatal("missing collision event diagnostic")
	}
	run(t, h, `
 local f=kaiju.vfx
 assert(f.current().trigger=="rain")
 assert(f.inspect{layer="Drops"}.layer.collision.shape=="plane")
 assert(f.validate{}.layers[3].eventBudget==48)
 assert(f.profile{time=0.6}.live==0)
 local p=f.profile{trigger="rain",time=0.6}
 assert(p.trigger=="rain" and p.dropped==0)
 assert(p.layers[1].live==0 and p.layers[2].live==6 and p.layers[3].live==48)
 f.patch{layer="Spray",set={eventBudget=12}}
 assert(f.profile{trigger="rain",time=0.6}.dropped==36)
 f.patch{layer="Spray",set={events={},eventBudget=0,rate=10}}
 assert(f.profile{trigger="rain",time=0.6}.dropped==0)
 f.preview{time=0.6}`)
	read := func(option string) []byte {
		return run(t, h, `assert(kaiju.vfx.current().trigger=="rain")
 kaiju.render.capture{target="vfx",width=192,height=96,times={0.6,0.2,0.6},columns=3`+option+`}`).PNG
	}
	a, b := read(""), read(`,trigger=""`)
	if len(a) == 0 || bytes.Equal(a, b) || !bytes.Equal(a, read(`,trigger="rain"`)) {
		t.Fatal("capture must inherit the preview trigger and isolate an override")
	}
	run(t, h, `local f=kaiju.vfx; f.current(); f.preview{trigger=""}`)
	run(t, h, `local f=kaiju.vfx; assert(f.current().trigger==""); f.preview{trigger="rain"}`)
	run(t, h, `
 local f=kaiju.vfx
 assert(f.current().trigger=="rain")
 f.patch{layer="Drops",set={events={},rate=1}}
 f.preview{}`)
	run(t, h, `assert(kaiju.vfx.current().trigger=="")`)
}

func TestHelixRecipeSession(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	sample, err := os.ReadFile("../../../docs/examples/automation/helix.lua")
	if err != nil {
		t.Fatal(err)
	}
	if result := run(t, h, string(sample)); len(result.PNG) == 0 {
		t.Fatal("missing helix diagnostic")
	}
}

func TestVFXParameters(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	sample, err := os.ReadFile("../../../docs/examples/automation/vfx-parameters.lua")
	if err != nil {
		t.Fatal(err)
	}
	if result := run(t, h, string(sample)); len(result.PNG) == 0 {
		t.Fatal("missing parameter contact sheet")
	}
	run(t, h, `
 local f=kaiju.vfx
 local d=f.current()
 assert(#d.parameters==3 and d.parameters[1].name=="charge")
 assert(d.parameters[1].min==0 and d.parameters[1].max==1 and d.parameters[1].default==1)
 assert(d.parameters[3].type=="vector" and d.parameters[3].vector[2]==1.8)
 assert(d.overrides.charge==0.5 and d.overrides.tint[3]==1 and d.overrides.drift[2]==2.2)
 assert(f.inspect{layer="Fountain"}.layer.bindings[1].target=="rate")
 assert(f.profile{time=0.5}.live==62)
 local replay=f.profile{time=0.5,trigger=d.trigger,parameters=d.overrides}
 assert(replay.live==32 and replay.overrides.charge==0.5)
 f.preview{time=0.5}`)
	capture := func(params string) []byte {
		frame, err := h(t.Context(), "capture", json.RawMessage(`{"target":"vfx","width":192,"height":128`+params+`}`))
		if err != nil {
			t.Fatal(err)
		}
		return frame.PNG
	}
	preview, defaults := capture(""), capture(`,"parameters":{}`)
	if len(preview) == 0 || bytes.Equal(preview, defaults) ||
		!bytes.Equal(preview, capture(`,"parameters":{"charge":0.5,"tint":[0.15,0.85,1,1],"drift":[0.8,2.2,0]}`)) {
		t.Fatal("capture did not replay the override snapshot")
	}
	for _, test := range []string{
		`f.preview{parameters={charge=1.2}}`, `f.preview{parameters={charge=0,tint={1,2,3}}}`,
		`f.profile{parameters={drift={1,2}}}`, `f.preview{parameters={missing=1}}`,
		`kaiju.render.capture{target="vfx",parameters={tint={1,1,1,2}}}`,
	} {
		raw, _ := json.Marshal(Args{"script": "local f=kaiju.vfx;f.current();" + test})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatalf("accepted %s", test)
		}
	}
	if !bytes.Equal(preview, capture("")) {
		t.Fatal("a private capture or rejected update changed the preview")
	}
	run(t, h, `
 local f=kaiju.vfx
 local d=f.current()
 d.parameters[1].min=0.75
 f.patch{set={parameters=d.parameters}}
 f.preview{time=0.5}`)
	run(t, h, `
 local f=kaiju.vfx
 local d=f.current()
 assert(d.overrides.charge==nil and d.overrides.tint[3]==1)
 f.preview{time=0.5,parameters={}}`)
	if !bytes.Equal(defaults, capture("")) {
		t.Fatal("clearing overrides did not restore defaults")
	}
	run(t, h, `
 local f=kaiju.vfx
 assert(next(f.current().overrides)==nil)
 f.patch{layer="Release",set={bindings={}}}
 f.patch{layer="Fountain",set={bindings={}}}
 f.patch{set={parameters={}}}
 assert(#f.inspect().parameters==0)`)
}

func TestVFXParametersSavedSource(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `
 local f=kaiju.vfx
 f.create{recipe="builtin/sparks",layer="Star"}
 f.patch{set={parameters={{name="charge",type="float",max=1,default=0}}}}
 f.patch{layer="Star",set={bindings={{parameter="charge",target="size"}}}}
 f.preview{parameters={charge=0.75}}`)
	run(t, h, `
 local f=kaiju.vfx
 local d=f.current()
 assert(d.parameters[1].default==0 and d.overrides.charge==0.75)
 f.save{path="Content/Signal.vfx"}`)
	run(t, h, `
 local f=kaiju.vfx
 local d=f.current()
 local saved=f.inspect{path=d.path,layer="Star"}
 assert(saved.parameters[1].default==0 and saved.layer.bindings[1].target=="size")
 assert(d.overrides.charge==0.75)
 d.parameters[1].max=0.5
 f.patch{set={parameters=d.parameters}}
 f.save{}`)
	run(t, h, `local d=kaiju.vfx.current(); assert(d.overrides.charge==nil and d.parameters[1].max==0.5)`)
}

func TestVFXIsolation(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	ro := Session("headless", o, Permissions{}).Handler()
	const start = `local f=kaiju.vfx;f.create{path="Content/Fail.vfx",recipe="builtin/campfire"};`
	for _, tc := range []struct {
		call         mcp.Handler
		script, want string
	}{
		{ro, "f.save()", "permission"},
		{h, "f.save();error('cancel')", "cancel"},
		{h, "f.save();return function() end", "serialize"},
		{h, "f.preview{};error('cancel')", "cancel"},
		{h, "f.variation{name='Trial'};error('cancel')", "cancel"},
		{h, "f.preview{solo='missing'}", "unknown"},
		{h, "f.preview{trigger='missing'}", "unknown"},
		{h, "f.preview{resolution='quarter'}", "live editor"},
		{h, "f.preview{overdraw=true}", "live editor"},
		{h, "f.preview{qualityPercent=25}", "live editor"},
		{h, "f.profile{trigger='missing'}", "unknown"},
		{h, "f.patch{layer='Smoke',set={rate=-2}}", "rate"},
		{h, "f.patch{revision='old',set={seed=123}}", "revision"},
		{h, "kaiju.stage.current():create('cube');f.preview{}", "separately"},
		{h, "f.variation{name='Trial'};kaiju.stage.current():create('cube')", "queue"},
		{h, "f.preview{};f.save()", "queue"},
	} {
		raw, _ := json.Marshal(Args{"script": start + tc.script})
		if _, err := tc.call(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.script, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Content/Fail.vfx")); !os.IsNotExist(err) || len(o.Current.Stage.Entities) != 0 {
		t.Fatal("failed script wrote project")
	}
	for _, name := range []string{"vfx.create", "vfx.patch", "vfx.bake_surface", "vfx.preview", "vfx.variation", "vfx.discard", "vfx.save", "vfx.current"} {
		raw, _ := json.Marshal(Args{"query": name})
		if _, err := h(t.Context(), "inspect", raw); err == nil {
			t.Fatal(name)
		}
	}
	run(t, h, `assert(#kaiju.vfx.variations()==0)`)
	run(t, ro, start+`f.preview{time=0.5,solo='Smoke'}`)
	run(t, ro, `local f=kaiju.vfx;assert(f.current().time==0.5); f.remove{layer="Smoke"}`)
	run(t, ro, `assert(kaiju.vfx.inspect{layer="Smoke"}.layer.name=="Smoke")`)
	if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"vfx"}`)); err == nil {
		t.Fatal("session leaked its private preview")
	}
}
