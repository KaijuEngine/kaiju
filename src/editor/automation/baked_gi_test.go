package automation

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/rendering/lighting"
)

func TestBakedGIProductionInput(t *testing.T) {
	field, err := lighting.NewProbeField([]lighting.ProbeGrid{{Spacing: 1, Size: [3]int{10, 10, 10}}})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := field.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	digest := lighting.GIDigest(archive)
	req := productionRequest{Profile: lighting.Default().Default, GI: &lighting.GIBake{
		Version: lighting.GIBakeVersion, Preview: true, Probes: 1000, Regions: 1,
		Bytes: len(archive), Field: field, Digest: digest, Fingerprint: digest,
	}}
	req.Profile.BakedGI.Enabled = true
	stream, err := productionInput(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(stream)
	if err != nil || !bytes.HasSuffix(raw, archive) {
		t.Fatalf("expected a separate binary archive: %v", err)
	}
	// Scale down the worker's JSON budget to test a larger draft with a
	// single read spanning the JSON and the first part of the payload.
	limit := int64(len(raw) - len(archive) + 7)
	var got productionRequest
	if err := readProductionInput(bytes.NewReader(raw), limit, &got); err != nil {
		t.Fatal(err)
	}
	if !got.GI.Preview || !slices.Equal(got.GI.Field.Words, field.Words) {
		t.Fatal("production worker lost the private preview")
	}
	if readProductionInput(bytes.NewReader(raw[:len(raw)-1]), limit, new(productionRequest)) == nil {
		t.Fatal("accepted a truncated payload")
	}
	raw[len(raw)-1] ^= 1
	if readProductionInput(bytes.NewReader(raw), limit, new(productionRequest)) == nil {
		t.Fatal("accepted a corrupt payload")
	}
}

func TestBakedGIAutomation(t *testing.T) {
	_, offline := contentProject(t)
	session := Session("headless", offline, Permissions{Save: true})
	defer session.Shutdown()
	h := session.Handler()
	run(t, h, `
 local s=kaiju.stage.current()
 local o=s:create("entity",{name="Room"})
 o.components={giVolume={Enabled=true,Mode="include",Size={2,2,2},Spacing=1}}
 s:create("cube",{name="Wall",position=vec3(0,-1,0)})
 s:save("BakedRoom")`)
	run(t, h, `
 local r=kaiju.render
 assert(r.gi_status().state=="idle")
 r.configure{stage=true,platform="android",bakedGI={quality="draft"}}
 assert(r.gi_inspect{platform="android"}.quality=="draft")
 r.configure{stage=true,platform="android",bakedGI={quality="high",spacing=.5,memoryMiB=3,seed=12}}
 local android=r.gi_inspect{platform="android"}
 assert(android.quality=="high" and android.settings.samples==128 and android.settings.bounces==3)
 assert(#android.qualities==4 and r.gi_inspect{platform=""}.quality=="medium")
 r.configure{stage=true,platform="android",bakedGI={quality="draft",samples=7}}
 android=r.gi_inspect{platform="android"}
 assert(android.quality=="custom" and android.settings.samples==7 and android.settings.bounces==1)
 assert(android.settings.spacing==.5 and android.settings.memoryMiB==3 and android.settings.seed==12)
 r.configure{stage=true,bakedGI={backend="cpu",samples=2,bounces=1,spacing=1,memoryMiB=1,seed=51,workers=1}}
 r.configure{stage=true,bakedGI={debug="coverage"}}
 assert(r.settings().effective.bakedGI.samples==2)
 local x=r.gi_inspect{layout=true,limit=1}
 assert(x.layout.probes>0 and x.layout.bytes>0 and x.nextOffset==1)
 assert(x.layout.grids[1].offset==0 and x.layout.grids[1].count>0)
 assert(x.classifications[1].mode=="static")
 local preview=r.gi_bake{preview=true}
 assert(preview.preview and preview.backend=="cpu" and preview.bytes>0)
 r.configure{stage=true,bakedGI={sampling="vertex"}}
 local updated=r.gi_inspect()
 assert(updated.preview and updated.current and updated.digest==preview.digest)
 assert(r.settings().effective.bakedGI.sampling=="vertex")`)
	reject := func(script string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatalf("expected failure: %s", script)
		}
	}
	reject("kaiju.render.save{}")
	reject("kaiju.render.configure{bakedGI={backend='unknown'}}")
	reject("kaiju.render.configure{bakedGI={quality='unknown'}}")
	reject("kaiju.render.configure{bakedGI={sampling='unknown'}}")
	reject("kaiju.render.gi_inspect{limit=201}")
	reject("kaiju.render.gi_cancel{jobId='not-mine'}")
	run(t, h, `
 local r=kaiju.render
 local result=r.gi_bake{}
 assert(not result.preview and r.gi_inspect().current)
 r.configure{stage=true,bakedGI={sampling="pixel"}}
 local x=r.gi_inspect()
 assert(x.current and x.digest==result.digest and x.fingerprint==result.fingerprint)
 assert(r.gi_inspect{platform="js"}.current)
 r.configure{stage=true,platform="js",bakedGI={sampling="vertex",quality="draft",debug="coverage",strength=1.25}}
 local web=r.gi_bake{platform="js"}
 assert(web.available and web.settings.samples==16 and web.settings.sampling=="vertex")
 r.save{}`)
	fresh := Session("headless", offline, Permissions{Save: true})
	defer fresh.Shutdown()
	h = fresh.Handler()
	run(t, h, `
 local r=kaiju.render
 local x=r.gi_inspect()
 assert(x.available and x.current and x.settings.enabled and x.backend=="cpu")
 assert(x.settings.sampling=="pixel")
 local web=r.gi_inspect{platform="js",layout=true}
 assert(web.current and web.settings.strength==1.25 and web.settings.debug=="coverage")
 assert(web.settings.sampling=="vertex" and web.layout.probes>0)
 r.configure{stage=true,platform="js",bakedGI={sampling="pixel",debug="gi"}}
 assert(r.gi_inspect{platform="js"}.current and r.gi_inspect{platform="js"}.digest==web.digest)
 local job=r.gi_bake{async=true}
 assert(job.state=="running" and r.gi_status().jobId==job.jobId)`)
	deadline := time.Now().Add(10 * time.Second)
	for {
		r := run(t, h, "return kaiju.render.gi_status()")
		data, _ := json.Marshal(r.Data)
		var report struct{ Value struct{ State string } }
		if err := json.Unmarshal(data, &report); err != nil {
			t.Fatal(err)
		}
		if report.Value.State == "complete" {
			break
		}
		if report.Value.State != "running" || time.Now().After(deadline) {
			t.Fatalf("unexpected status: %s", data)
		}
		time.Sleep(time.Millisecond)
	}
	run(t, h, `
 local r=kaiju.render
 local j=r.gi_status()
 assert(r.gi_apply{jobId=j.jobId}.available)
 r.configure{stage=true,bakedGI={seed=19}}
 assert(not r.gi_inspect().current)`)
	reject("kaiju.render.gi_apply{jobId=kaiju.render.gi_status().jobId}")
	run(t, h, `
 local r=kaiju.render
 r.gi_bake{remove=true}
 assert(not r.settings().bakedGI.available)
 r.save{}`)
}
