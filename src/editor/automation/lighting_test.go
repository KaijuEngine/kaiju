package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func TestOfflineLightingRefreshesDebugBeforeReply(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.render.configure{atmosphere={hour=16}} kaiju.render.save{}`)
	raw, err := os.ReadFile(filepath.Join(root, ".kaiju", "debug", lighting.AssetKey))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := lighting.Decode(raw)
	if err != nil || cfg.Default.Atmosphere.Hour != 16 {
		t.Fatalf("stale lighting: %v, %v", cfg.Default.Atmosphere.Hour, err)
	}
}

func TestLightingSpriteProfile(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.stage.current():save("Sprites")`)
	run(t, h, `
local r=kaiju.render
r.configure{stage=true,post={bloom=.25, passes={{id="lens",effect="lensDistortion"},{id="grain",effect="filmGrain"}}}}
r.configure{stage=true,post={toneMap="none"}}
local post=r.settings().effective.post
assert(post.toneMap=="none" and post.bloom==.25)
assert(post.passes[1].id=="lens" and post.passes[2].id=="grain")
r.configure{stage=true,preset="2d"}
r.save{}`)
	d, err := authoring.Open(root, "Sprites")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	run(t, Session("headless", &Offline{Current: d}, Permissions{}).Handler(), `
local s=kaiju.render.settings()
local p=s.effective
assert(p.post.enabled and p.post.toneMap=="none" and p.post.bloom==0)
assert(not p.post.passes or #p.post.passes==0)
assert(not p.atmosphere.enabled and not p.reflections.enabled)
assert(s.config.default.post.toneMap=="aces")`)
}

func TestStageLightControlsRoundTrip(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `
local s = kaiju.stage.current()
local lamp = s:create("light", {name="Lamp",fields={Type=2}})
local defaults = lamp:describe().components.light
assert(defaults.Range == 0 and defaults.ShadowPriority == 0)
lamp.components = {light={Range=8.5, ShadowPriority=2}}
s:save("Lights")`)
	reopen := func(script string) {
		t.Helper()
		d, err := authoring.Open(root, "Lights")
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		run(t, Session("headless", &Offline{Current: d}, Permissions{Save: true}).Handler(), `
local s = kaiju.stage.current()
local lamp = s:find("Lamp")[1]
local controls = lamp:describe().components.light
assert(controls.Type == 2 and controls.CastsShadows)
`+script)
	}
	reopen(`
assert(controls.Range == 8.5 and controls.ShadowPriority == 2)
lamp.components = {light={Range=0, ShadowPriority=0}}
s:save()`)
	reopen(`assert(controls.Range == 0 and controls.ShadowPriority == 0)`)
}

func TestLightingEnvironmentAuthoring(t *testing.T) {
	root, o := contentProject(t)
	for file, data := range map[string]string{
		"sky.hdr":    "#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 1 +X 2\n\x80\x90\x40\x80\x20\x40\x80\x82",
		"grade.cube": "LUT_3D_SIZE 2\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1\n",
		"bad.cube":   "LUT_3D_SIZE 2\n1 1 1",
	} {
		if err := os.WriteFile(filepath.Join(root, "Content", file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.stage.current():save("TestLighting")`)
	run(t, h, `
kaiju.render.configure{stage=true,
  shadows={clustered=false},
  atmosphere={clock=true, hour=18, samples=12, stageSun=true, worldSky=true, fogSquared=true, volumes={{density=.01},{center={1,2,3},radius=10}}},
  reflections={normalFilter=.6, probes={{radius=7},{radius=5,rotation=50}}},
  post={toneMap="neutral", tint={.9,.97,1}, volumes={{exposure=1.5,radius=4}}}}
kaiju.render.environment{stage=true,path="Content/sky.hdr"}
kaiju.render.environment{stage=true,probe=2,path="Content/sky.hdr"}
kaiju.render.environment{stage=true,probe=8,path="Content/sky.hdr"}
kaiju.render.lut{stage=true,path="Content/grade.cube"}
kaiju.render.configure{stage=true,
  atmosphere={volumes={{radius=20}}},reflections={probes={{rotation=90}}},post={bloom=.2}}
local x=kaiju.render.settings()
assert(x.effective.atmosphere.volumes[2].center[3]==3)
assert(x.effective.atmosphere.volumes[1].density>.009)
assert(x.effective.reflections.probes[1].radius==7)
assert(x.effective.reflections.probes[2].rotation==50)
assert(x.effective.post.volumes[1].exposure==1.5)
assert(x.effective.reflections.map==true and x.effective.reflections.probes[2].map==true)
assert(x.effective.post.lut==true and x.config.default.post.lut==false)
kaiju.render.save{}`)
	d, err := authoring.Open(root, "TestLighting")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h = Session("headless", &Offline{Current: d}, Permissions{}).Handler()
	for _, script := range []string{
		`kaiju.render.configure{atmosphere={volumes={{},{},{},{},{radius=1}}}}`,
		`kaiju.render.configure{atmosphere={fogColor={1,1}}}`,
		`kaiju.render.configure{atmosphere={volumes={{badField=1}}}}`,
		`kaiju.render.configure{reflections={probes={{map="input"}}}}`,
		`kaiju.render.configure{shadows={post={bloom=1}}}`,
		`kaiju.render.configure{post={toneMap="unknown"}}`,
		`kaiju.render.configure{post={lut="bad"}}`,
		`kaiju.render.environment{probe=9,path="Content/sky.hdr"}`,
		`kaiju.render.environment{path="Content/../sky.hdr"}`,
		`kaiju.render.lut{path="Content/bad.cube"}`,
		`kaiju.render.lut{stage=true,remove=true} kaiju.render.save{}`,
		`kaiju.render.environment{stage=true,remove=true} error("rollback")`,
	} {
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatal(script)
		}
	}
	run(t, h, `
local p=kaiju.render.settings().effective
assert(p.atmosphere.hour==18 and p.post.toneMap=="neutral")
assert(p.clustered and kaiju.render.settings().config.default.clustered)
assert(p.atmosphere.stageSun and p.atmosphere.worldSky and p.atmosphere.fogSquared and p.reflections.probes[8].map)
assert(p.reflections.map and p.reflections.probes[2].map and p.post.lut)
kaiju.render.environment{stage=true,probe=2,remove=true}
kaiju.render.lut{stage=true,remove=true}
local q=kaiju.render.settings().effective
assert(q.reflections.map and not q.reflections.probes[2].map and not q.post.lut)`)
}

func TestLightingRayTracingReport(t *testing.T) {
	report := RayTracingReport(new(rendering.GPUDevice))
	if report["deviceEnabled"] != false || report["dispatched"] != false || report["instances"] != 0 ||
		report["accelerationBytes"] != uint64(0) || report["historyBytes"] != uint64(0) {
		t.Fatalf("disabled device: %+v", report)
	}
}

func TestLightingRayTracing(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.stage.current():save("TestRayLighting")`)
	run(t, h, `
assert(not kaiju.render.settings().effective.rayTracing.enabled)
kaiju.render.configure{platform="windows",rayTracing={quality="high",samples=5}}
kaiju.render.configure{platform="windows",rayTracing={localShadows=false}}
kaiju.render.configure{stage=true,platform="windows",rayTracing={quality="off"}}
kaiju.render.configure{platform="linux",rayTracing={enabled=true}}
kaiju.render.configure{platform="darwin",rayTracing={quality="advanced",giQuality="custom",giDistance=3,indirectSamples=3,backend="query",debug="gi"}}
kaiju.render.configure{platform="darwin",rayTracing={reflectionStrength=1.2,maxRoughness=.4}}
local r=kaiju.render.settings{platform="windows"}
assert(r.config.overrides["@windows"].rayTracing.samples==5)
assert(not r.config.overrides["@windows"].rayTracing.localShadows)
assert(not r.effective.rayTracing.enabled and r.effective.rayTracing.quality=="off")
assert(kaiju.render.settings{platform="linux"}.effective.rayTracing.samples==2)
kaiju.render.save{}`)
	d, err := authoring.Open(root, "TestRayLighting")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h = Session("headless", &Offline{Current: d}, Permissions{}).Handler()
	for _, patch := range []string{`backend="invalid"`, `debug="invalid"`, `samples=9`, `quality="unknown"`, `historyWeight=1`, `quality="off",enabled=true`, `maxLights=1.5`, `other=true`, `indirectSamples=0`, `giStrength=-1`, `giQuality="advanced"`, `giQuality=""`, `reflectionDistance=-1`, `maxRoughness=2`} {
		raw, _ := json.Marshal(Args{"script": `kaiju.render.configure{platform="windows",rayTracing={` + patch + `}}`})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Errorf("accepted %s", patch)
		}
	}
	run(t, h, `
local r=kaiju.render.settings{platform="windows"}.effective.rayTracing
local advanced=kaiju.render.settings{platform="darwin"}.effective.rayTracing
assert(advanced.backend=="query" and advanced.debug=="gi")
assert(advanced.reflections and advanced.globalIllumination and advanced.giQuality=="custom" and advanced.indirectSamples==3)
assert(advanced.giDistance==3 and math.abs(advanced.reflectionStrength-1.2)<.001 and math.abs(advanced.maxRoughness-.4)<.001)
assert(r.quality=="off" and not r.enabled)
kaiju.render.configure{stage=true,platform="windows",remove=true}
r=kaiju.render.settings{platform="windows"}.effective.rayTracing
assert(r.enabled and r.quality=="high" and r.giQuality=="medium" and r.samples==5 and not r.localShadows)
assert(not kaiju.render.settings{platform="android"}.effective.rayTracing.enabled)
kaiju.render.configure{platform="windows",rayTracing={quality="low"}}
r=kaiju.render.settings{platform="windows"}.effective.rayTracing
assert(r.samples==1 and not r.animated and not r.foliage)`)
}

func TestLightingGIControls(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.stage.current():save("GIPreview")`)
	run(t, h, `
local r=kaiju.render
local p=r.settings().effective
assert(p.maxAnisotropy==0 and p.giTargetFPS==0)
assert(p.streamingPoolMiB==0 and p.streamingUploadsPerFrame==0)
assert(p.streamingCompression==false and p.streamingCompressedPoolMiB==0)
r.configure{stage=true,maxAnisotropy=8,giTargetFPS=120,streamingPoolMiB=48,streamingUploadsPerFrame=7,
  streamingCompression=true,streamingCompressedPoolMiB=12,
  rayTracing={quality="advanced",giQuality="custom",indirectSamples=3,giDistance=9,giStrength=.5,
              backend="query",maxDistance=45,denoise=false,historyWeight=.25}}
r.configure{stage=true,rayTracing={quality="low"}}
local preview=r.configure{stage=true,rayTracing={debug="coverage"}}
assert(preview.rayTracing.debug=="coverage")
r.configure{stage=true,rayTracing={debug="off"}}
r.save{}`)
	d, err := authoring.Open(root, "GIPreview")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	h = Session("headless", &Offline{Current: d}, Permissions{}).Handler()
	for _, patch := range []string{
		"maxAnisotropy=3", "maxAnisotropy=1.5", "giTargetFPS=-1", "giTargetFPS=1001",
		"shadows={maxAnisotropy=2}", "rayTracing={giTargetFPS=60}",
		"streamingPoolMiB=-1", "streamingPoolMiB=4097", "streamingUploadsPerFrame=1025", "shadows={streamingPoolMiB=1}",
		"streamingCompressedPoolMiB=-1", "streamingCompressedPoolMiB=4097", "streamingCompression=1", "shadows={streamingCompression=true}",
		`rayTracing={globalIllumination=false,debug="coverage"}`,
	} {
		raw, _ := json.Marshal(Args{"script": "kaiju.render.configure{stage=true," + patch + "}"})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Errorf("accepted %s", patch)
		}
	}
	run(t, h, `
local r=kaiju.render
local settings=r.settings()
assert(settings.config.default.maxAnisotropy==0 and settings.config.default.giTargetFPS==0)
local p=settings.effective
assert(p.maxAnisotropy==8 and p.giTargetFPS==120)
assert(p.streamingPoolMiB==48 and p.streamingUploadsPerFrame==7)
assert(p.streamingCompression==true and p.streamingCompressedPoolMiB==12)
local t=p.rayTracing
assert(t.enabled and t.quality=="low" and t.samples==1 and t.debug=="off")
assert(t.globalIllumination and t.giQuality=="custom" and t.indirectSamples==3)
assert(t.giDistance==9 and t.giStrength==.5 and t.backend=="query")
assert(t.maxDistance==45 and not t.denoise and t.historyWeight==.25)
r.configure{stage=true,maxAnisotropy=0,streamingCompression=false,streamingCompressedPoolMiB=0,rayTracing={quality="off"}}
assert(r.settings().effective.streamingCompression==false and r.settings().effective.streamingCompressedPoolMiB==0)
p=r.configure{stage=true,rayTracing={quality="medium"}}
assert(p.maxAnisotropy==0 and p.giTargetFPS==120 and not p.rayTracing.enabled)
p=r.configure{stage=true,giTargetFPS=0,rayTracing={enabled=true,giStrength=2}}
assert(p.giTargetFPS==0 and p.rayTracing.enabled and p.rayTracing.giStrength==2)`)
}

func TestLightingExample(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	source, err := os.ReadFile("../../../docs/examples/automation/environment.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, string(source))
	run(t, h, `kaiju.render.configure{stage=true,atmosphere={volumes={{},{radius=17,density=.05}}}}
local p=kaiju.render.settings().effective
assert(p.atmosphere.hour==16 and p.atmosphere.volumes[1].radius==6 and p.atmosphere.volumes[2].radius==17)
assert(p.post.toneMap=="neutral" and p.reflections.enabled)`)
}

func TestSkylightBake(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `kaiju.render.configure{stage=true,skylight={resolution=16,color={1,.9,.8},interval=2}}
 kaiju.render.bake{center={-2,1,3}}
 local x=kaiju.render.settings()
 assert(x.bake.matches and x.bake.bytes==32768 and x.effective.skylight.mode=="baked")
 kaiju.render.save{}`)
	h = Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `assert(kaiju.render.settings().bake.matches)`)
	for _, s := range []string{`kaiju.render.configure{skylight={resolution=15}}`, `kaiju.render.configure{skylight={unknown=1}}`, `kaiju.render.configure{skylight={transmission=1.1}}`, `kaiju.render.bake{remove=true} error("rollback")`} {
		raw, _ := json.Marshal(Args{"script": s})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatal(s)
		}
	}
	run(t, h, `assert(kaiju.render.settings().bake.matches)
 kaiju.render.bake{remove=true}
 assert(not kaiju.render.settings().bake.available)
 kaiju.render.save{}`)
}

func TestLightingAuthoring(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	ro := Session("headless", o, Permissions{}).Handler()
	run(t, h, `kaiju.render.configure{preset="ultra",shadows={distance=777}}
 kaiju.render.configure{platform="android",preset="performance"}
 assert(kaiju.render.settings().effective.distance==777)`)
	run(t, ro, `assert(kaiju.render.settings().effective.distance~=777)`)
	for _, s := range []string{`kaiju.render.save{}`, `kaiju.render.configure{shadows={distance=-1}}`, `kaiju.render.configure{shadows={unknown=1}}`, `kaiju.render.configure{preset="off"} error("rollback")`} {
		raw, _ := json.Marshal(Args{"script": s})
		if _, err := ro(t.Context(), "execute", raw); err == nil {
			t.Fatal(s)
		}
	}
	run(t, ro, `assert(kaiju.render.settings().effective.enabled)`)
	stale := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, stale, `kaiju.render.configure{preset="performance"}`)
	run(t, h, `kaiju.render.configure{stage=true,preset="off"}
 assert(not kaiju.render.settings().effective.enabled)
 kaiju.render.configure{stage=true,remove=true}
 assert(kaiju.render.settings().effective.distance==777)
 kaiju.render.save{}`)
	raw, _ := json.Marshal(Args{"script": "kaiju.render.save{}"})
	if _, err := stale(t.Context(), "execute", raw); err == nil {
		t.Fatal("saved over a newer profile")
	}
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	run(t, Session("headless", &Offline{Current: d}, Permissions{}).Handler(), `
 local c=kaiju.render.settings().config
 assert(c.default.distance==777 and c.overrides["@android"].memoryMiB==64)`)
}
