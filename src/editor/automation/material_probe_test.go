package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestStudioTimingPercentiles(t *testing.T) {
	n := func(seq uint64, ms int) rendering.GPUFrameTiming {
		s := rendering.GPUFrameTiming{Sequence: seq, Supported: true, Duration: time.Duration(ms) * time.Millisecond, Count: 1}
		s.Passes[0] = rendering.GPUPassTiming{Name: "opaque", Duration: s.Duration / 2}
		return s
	}
	r := summarizeGPU([]rendering.GPUFrameTiming{n(0, 20), n(1, 6), n(1, 0), n(3, 8), n(4, 10), n(5, 4)})
	if !r.Supported || r.Frames != 4 || r.Skipped != 1 || r.MedianMS != 7 || r.P95MS != 10 || r.Passes["opaque"].MedianMS != 3.5 {
		t.Fatal(r)
	}
	if r.MADMS != 2 || r.Passes["opaque"].MADMS != 1 || r.Passes["opaque"].Samples != 4 {
		t.Fatal(r)
	}
	if s := summarizeGPU(nil); s.Supported || s.Reason == "" {
		t.Fatal(s)
	}
}

func TestStudioDiagnosticGuards(t *testing.T) {
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	f, _ := studioFrame(nil, ms.Revision(s))
	for _, j := range []StudioJob{{Frame: f, Frames: 241}, {Frame: f, Points: []image.Point{{X: -1}}}, {Frame: f, Points: []image.Point{{}}, Origin: "nodes/unknown"}, {Frame: f}, {Frame: StudioFrame{}, Frames: 1}} {
		if _, err := RunStudioJob(t.Context(), "", s, j); err == nil {
			t.Fatalf("accepted %+v", j)
		}
	}
}

func TestStudioProbeExcludesEditorOverlays(t *testing.T) {
	frame, err := studioFrame(nil, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, replay := range []studioReplay{
		{Frame: frame},
		{Frame: frame, Diagnostic: []byte("probe")},
		{Frame: frame, Diagnostic: []byte("coverage"), Coverage: true},
	} {
		// Worker protocol isolation: no stage marker entities or viewport grid
		// and environment overrides should reach a preview replay.
		req := studioRequest("project", []byte("material"), &replay, 1)
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var wire struct {
			Display *json.RawMessage
		}
		if err := json.Unmarshal(raw, &wire); err != nil {
			t.Fatal(err)
		}
		if wire.Display != nil || len(req.Stage.Entities) != 0 || req.Studio.Replay.Frame != frame {
			t.Fatalf("Studio replay inherited viewport overlays or changed the snapshot: %+v", req)
		}
	}
}

func TestStudioProbeVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	root, _ := contentProject(t)
	s, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	s.Doc = m.New("HDR", m.DomainUnlit)
	s.Doc.Nodes = []m.Node{m.Constant("ink", m.Color, 3, -.125, .625)}
	s.Doc.Outputs["color"] = "ink"
	s.Blend = "opaque"
	f, err := studioFrame(Args{"width": 128, "height": 128, "mesh": "plane"}, ms.Revision(s))
	if err != nil {
		t.Fatal(err)
	}
	job := StudioJob{Frame: f, Points: []image.Point{{X: 64, Y: 64}, {X: 0, Y: 0}}, Origin: "nodes/ink"}
	r, err := RunStudioJob(t.Context(), root, s, job)
	if err != nil {
		t.Fatal(err)
	}
	p := r.Probes[0]
	if !p.Hit || p.HDR[0] != 3 || p.HDR[1] != -.125 || p.Value[2] != .625 || r.Probes[1].Hit || p.UV[0] < .45 || p.UV[0] > .55 {
		t.Fatal(r.Probes)
	}
	clean, err := StudioThumbnail(t.Context(), root, s, f.Width, f.Height, f.Mesh, f.Time, "studio", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(r.Image.Pix, clean.Pix) {
		t.Fatal("diagnostic rendering changed the uninstrumented display image")
	}
	r, err = RunStudioJob(t.Context(), root, s, StudioJob{Frame: f, Coverage: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Statistics["maxCoverage"] != float64(1) {
		t.Fatal(r.Statistics)
	}
	r, err = RunStudioJob(t.Context(), root, s, StudioJob{Frame: f, Frames: 5, IncludeImage: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Profile.Supported && (r.Profile.Frames < 1 || r.Profile.P95MS < r.Profile.MedianMS) {
		t.Fatal(r.Profile)
	}
	if r.Image == nil || !bytes.Equal(clean.Pix, r.Image.Pix) {
		t.Fatal("timed replay must preserve the quality comparison image")
	}
}

func TestStudioProbeProductionPresets(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	root, _ := contentProject(t)
	for _, preset := range []string{"toon-glass", "pbr", "heat", "water"} {
		t.Run(preset, func(t *testing.T) {
			s, err := ms.FromPreset(preset)
			if err != nil {
				t.Fatal(err)
			}
			rev := ms.Revision(s)
			f, err := studioFrame(Args{"width": 128, "height": 128, "mesh": "sphere", "time": 1.25}, rev)
			if err != nil {
				t.Fatal(err)
			}
			r, err := RunStudioJob(t.Context(), root, s, StudioJob{Frame: f, Points: []image.Point{{X: 64, Y: 64}}, Differences: preset == "toon-glass"})
			if err != nil {
				t.Fatal(err)
			}
			p := r.Probes[0]
			if !p.Hit || p.Normal.Length() < .99 || p.View.Length() < .99 || p.Light.Length() < .99 || p.Position[2] <= 0 || p.Display[3] == 0 || rev != ms.Revision(s) {
				t.Fatalf("invalid fragment %+v", p)
			}
			if preset == "toon-glass" && (len(p.Differences) != 3 || len(p.Differences[2].Dependencies) == 0 || p.HDR[3] >= 1 || p.Display == p.HDR) {
				t.Fatalf("missing transparency or effects %+v", p)
			}
		})
	}
}

func TestStudioProbeCoverageAndClockVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	studioSDK(t)
	root, _ := contentProject(t)
	s := ms.State{Blend: "masked", Doc: m.New("Motion", m.DomainUnlit)}
	s.Doc.Nodes = []m.Node{
		m.Constant("ink", m.Color, .3, .5, .8), m.Apply("mesh", "position"), m.Apply("now", "time"),
		m.Constant("zero", m.Float, 0), m.Apply("offset", "vec3", "zero", "zero", "now"), m.Apply("animated", "add", "mesh", "offset"),
		m.Apply("st", "uv"), m.Apply("u", "x", "st"),
	}
	s.Doc.Outputs = map[string]string{"position": "animated", "color": "ink", "opacity": "u"}
	f, err := studioFrame(Args{"width": 128, "height": 128, "mesh": "plane", "time": .25}, ms.Revision(s))
	if err != nil {
		t.Fatal(err)
	}
	f.Fit = false
	points := []image.Point{{X: 50, Y: 64}, {X: 78, Y: 64}}
	for _, clock := range []matrix.Float{.25, .5} {
		f.Time = clock
		r, err := RunStudioJob(t.Context(), root, s, StudioJob{Frame: f, Points: points})
		if err != nil {
			t.Fatal(err)
		}
		if r.Probes[0].Hit || !r.Probes[1].Hit || matrix.Abs(r.Probes[1].Position[2]-clock) > .00001 {
			t.Fatalf("masked clock %v: %+v", clock, r.Probes)
		}
	}
	// Two same-facing transparent quads, with the nearer one submitted first.
	// Both are covered, but the nearest surviving fragment must have Z=.5.
	verts, idx := rendering.MeshQuadData()
	mesh := kaiju_mesh.KaijuMesh{Name: "Sheets"}
	for _, z := range []matrix.Float{.5, 0} {
		start := uint32(len(mesh.Verts))
		for _, v := range verts {
			v.Position[2] = z
			mesh.Verts = append(mesh.Verts, v)
		}
		for _, i := range idx {
			mesh.Indexes = append(mesh.Indexes, start+i)
		}
	}
	raw, err := mesh.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	for file, data := range map[string][]byte{".kaiju.json": []byte(`{"id":"root","files":{"Sheets.glb":{"id":"sheets"}}}`), "Sheets.glb": raw} {
		if err := os.WriteFile(filepath.Join(root, "Content", file), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	f.Mesh, f.Time = "sheets", 0
	s.Blend = "transparent"
	f.Revision = ms.Revision(s)
	r, err := RunStudioJob(t.Context(), root, s, StudioJob{Frame: f, Points: points})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range r.Probes {
		if !p.Hit || matrix.Abs(p.Position[2]-.5) > .0001 || p.HDR == p.Display {
			t.Fatalf("incorrect transparent fragment %+v", p)
		}
	}
	coverage, err := RunStudioJob(t.Context(), root, s, StudioJob{Frame: f, Coverage: true})
	if err != nil {
		t.Fatal(err)
	}
	if coverage.Statistics["maxCoverage"] != float64(2) {
		t.Fatal(coverage.Statistics)
	}
}

func TestStudioDiagnosticsMCP(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local m=kaiju.material
 local s=m.create{preset="toon-glass"}
 assert(#m.trace().values>1)
 local t=m.trace{origin="nodes/tint"}
 assert(t.type=="color" and t.revision==s.revision)
 assert(not pcall(m.trace,{origin="nodes/no-such-node"}))
 assert(not pcall(m.probe,{x=-1}))
 assert(not pcall(m.probe,{time=-1}))
 assert(not pcall(m.gpu_profile,{frames=241}))
 assert(not pcall(m.gpu_profile,{withoutLayer=false}))
 assert(not pcall(m.gpu_profile,{withoutLayer='missing'}))
 assert(not pcall(m.probe,{withoutLayer='layer.highlight'}))
 assert(not pcall(m.overdraw,{revision="stale"}))`)
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		return
	}
	studioSDK(t)
	run(t, h, `local m=kaiju.material
 local s=m.create{preset="toon-glass"}
 local p=m.probe{width=96,height=96,origin="nodes/tint"}
 assert(p.hit and p.revision==s.revision and p.value[2]>.55)
 local profile=m.gpu_profile{width=96,height=96,frames=8,withoutLayer="layer.highlight"}
 assert((profile.supported and profile.frames>0 and profile.p95MS>=profile.medianMS) or #profile.reason>0)
 assert(profile.requestedFrames==8 and profile.warmupFrames==12 and #profile.device>0)
 if profile.supported then
   local c=profile.comparison
   assert(c.withoutLayer=="layer.highlight" and c.bypassed.requestedFrames==8)
   assert(c.bypassed.time==profile.time and c.bypassed.width==profile.width)
   assert(c.bypassed.supported and c.change and c.change.medianMS==c.bypassed.medianMS-profile.medianMS)
   assert(profile.madMS>=0 and profile.passes.opaque.samples>0)
 end
 assert(m.inspect().revision==s.revision)
 local h=m.overdraw{width=96,height=96}
 assert(h.coveredPixels>0 and h.maxCoverage==1)`)
}
