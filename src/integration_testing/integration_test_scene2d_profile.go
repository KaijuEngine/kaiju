//go:build editor && debug

package integration_testing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/engine/systems/tilemap"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() { tests["profile-2d"] = profileScene2D }

type sceneProfile struct {
	Scene, Device, Platform, Toolchain string
	Width, Height, Samples, Settle     int
	Passes                             []sceneMeasurement
}

type sceneMeasurement struct {
	Name                                                                                       string
	GPU50, GPU95, Record50, Record95, RecordMax, Wall95, Action95, EnterMS                     float64 // milliseconds
	Batches, Instances, Largest, Materials, Bindings, Changes, Transparent, Ordered, Triangles int
	Device                                                                                     rendering.DeviceAllocations
	IntervalAllocations, IntervalFrees                                                         uint64
	Stream                                                                                     *grid.StreamStats `json:",omitempty"`
	Physics                                                                                    *physics2d.Stats  `json:",omitempty"`
}

func (m *sceneMeasurement) count(rows []rendering.WorldBatch) {
	m.Batches = len(rows)
	materials := map[string]bool{}
	bindings := map[int]bool{}
	for i, b := range rows {
		materials[b.Material] = true
		bindings[b.Binding] = true
		m.Instances += b.Instances
		m.Largest = max(m.Largest, b.Instances)
		m.Triangles += b.Triangles
		if b.Transparent {
			m.Transparent++
		}
		if b.Order != nil {
			m.Ordered++
		}
		if i > 0 && rows[i-1].Binding != b.Binding {
			m.Changes++
		}
	}
	m.Materials, m.Bindings = len(materials), len(bindings)
}

func durationPercentile(values []time.Duration, p int) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return float64(values[(len(values)*p+99)/100-1]) / float64(time.Millisecond)
}

type scenePhase struct {
	name  string
	enter func()
	frame func(int)
}

// Load the saved Stage through the runtime's component binder, without an
// editor workspace or a custom GameHost. No project files are written.
func profileScene2D(h *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root, out := os.Getenv("KAIJU_SCENE2D_PROJECT"), os.Getenv("KAIJU_SCENE2D_PROFILE")
	if !filepath.IsAbs(root) || !filepath.IsAbs(out) {
		panic("run TestProfile2D with a generated scene directory")
	}
	doc, err := authoring.Open(root, "")
	must(err)
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = doc.Files
	db.SetProjectContentIndex(doc.Cache.List())
	h.LightingProfiles, err = lighting.ReadProject(doc.Files)
	must(err)
	device := h.Window.GpuInstance.PrimaryDevice()
	name := filepath.Base(root)
	result := sceneProfile{Scene: name, Device: device.PhysicalDevice.Properties.DeviceName, Platform: runtime.GOOS + "/" + runtime.GOARCH, Toolchain: runtime.Version(), Width: h.Window.Width(), Height: h.Window.Height(), Samples: 64, Settle: 16}
	view, ok := h.RenderViews.Default()
	if !ok {
		panic("missing primary render view")
	}
	view.SetLayerMask(rendering.RenderLayerWorld)
	// A streamed layer can have no visible chunks in its first frame.
	// Keep the attachment clear/present path active across scene changes.
	base, err := h.MaterialCache().Material(assets.MaterialDefinitionBasic)
	must(err)
	h.Drawings.RequireWorldPass(base)
	h.SetSimulationPaused(true)
	stop := device.ObserveGPUTiming()
	// Platformer input lives in its game project. Retain its actual physics
	// bodies, collision contours and dynamic player for the resting-contact run.
	if name == "Platformer" {
		for i := range doc.Stage.Entities {
			e := &doc.Stage.Entities[i]
			e.DataBinding = slices.DeleteFunc(e.DataBinding, func(b stages.EntityDataBinding) bool { return b.RegistraionKey == "test-runner" })
		}
	}
	var stage stages.LoadResult
	actors := map[string]*engine.Entity{}
	load := func() {
		stage = doc.Stage.Load(h)
		for _, e := range stage.Entities {
			actors[e.Name()] = e
		}
		view.SetCamera(h.PrimaryCamera())
	}
	unload := func() {
		for _, e := range stage.Roots {
			h.DestroyEntity(e)
		}
		clear(actors)
	}
	pan := func(x matrix.Float) {
		e := actors["Frame"]
		p := e.Transform.Position()
		p[0] = x
		e.Transform.SetPosition(p)
		e.NamedData("CameraModule")[0].(*camera.CameraModule).SyncPose()
	}
	preset := func(name string) func() {
		return func() { p, err := lighting.Preset(name); must(err); must(view.SetLighting(p)) }
	}
	phases := []scenePhase{{"still", load, nil}}
	switch name {
	case "Story", "Pixel", "Mixed", "Pan":
		phases = append(phases, scenePhase{"pan", nil, func(i int) { pan(matrix.Float(i%80) * .1) }},
			scenePhase{"away", func() { pan(60) }, nil}, scenePhase{"return", func() { pan(0) }, nil})
		if name == "Mixed" {
			phases = append(phases, scenePhase{"performance", preset("performance"), nil}, scenePhase{"balanced", preset("balanced"), nil})
		}
	case "Artwork":
		swap := func(id string) func() {
			return func() { e := actors["Traveler"]; s := *sprite.RuntimeFor(e); s.Variation = id; must(s.Refresh(e, h)) }
		}
		phases = append(phases, scenePhase{"plain", swap("plain"), nil}, scenePhase{"dressed", swap("dressed"), nil})
	case "Puppet":
		phases = append(phases, scenePhase{"wave", nil, func(i int) { must(sprite.PlaybackFor(actors["Hero"]).Seek(float64(i%60) / 60)) }})
	case "Isometric":
		phases = append(phases, scenePhase{"cold", func() {
			g := grid.LayerFor(actors["Marsh"]).Grid()
			p := g.Center(tilemap.Coord{X: 256})
			e := actors["Frame"]
			e.Transform.SetPosition(matrix.Vec3{p[0], p[1], e.Transform.Position()[2]})
		}, nil}, scenePhase{"return", func() {
			e := actors["Frame"]
			e.Transform.SetPosition(matrix.Vec3{0, 0, e.Transform.Position()[2]})
		}, nil})
	case "Platformer":
		phases = append(phases, scenePhase{"collision", nil, func(int) { h.Physics2D().Step(1.0 / 60) }})
	}
	phases = append(phases, scenePhase{"retire", unload, nil}, scenePhase{"reload", load, nil}, scenePhase{"retire-again", unload, nil})
	var run func(int)
	run = func(idx int) {
		if idx == len(phases) {
			stop()
			doc.Close()
			data, err := json.MarshalIndent(result, "", "  ")
			must(err)
			must(os.WriteFile(out+".json", data, 0644))
			fmt.Println("profile-2d passed", name)
			os.Exit(0)
			return
		}
		phase := phases[idx]
		fmt.Println(name, phase.name)
		before := device.LogicalDevice.Allocations()
		var timer chrono.HighResolutionTimer
		var enter time.Duration
		if phase.enter != nil {
			timer.Start()
			phase.enter()
			enter = timer.Elapsed()
		}
		var gpu, record, wall, action []time.Duration
		skip := result.Settle
		last := device.GPUTiming().Sequence
		start := time.Now()
		i := 0
		var tick func()
		tick = func() {
			if time.Since(start) > 10*time.Second {
				panic("Vulkan GPU timestamp or present timeout")
			}
			now := device.GPUTiming()
			if now.Supported && now.Sequence != last && now.Duration > 0 {
				last = now.Sequence
				if skip > 0 {
					skip--
				} else {
					c := now.CPU
					gpu = append(gpu, now.Duration)
					record = append(record, c.Record)
					wall = append(wall, c.Between+c.Fence+c.Acquire+c.Setup+c.Record+c.Submit+c.Present+c.Pacing)
				}
			}
			if len(gpu) < result.Samples {
				if phase.frame != nil {
					timer.Start()
					phase.frame(i)
					elapsed := timer.Elapsed()
					if skip == 0 {
						action = append(action, elapsed)
					}
				}
				i++
				if phase.name != "collision" {
					h.StepSimulation()
				}
				h.RunAfterFrames(1, tick)
				return
			}
			m := sceneMeasurement{
				Name: phase.name, Device: device.LogicalDevice.Allocations(),
				GPU50: durationPercentile(gpu, 50), GPU95: durationPercentile(gpu, 95),
				Record50: durationPercentile(record, 50), Record95: durationPercentile(record, 95),
				RecordMax: durationPercentile(record, 100), Wall95: durationPercentile(wall, 95),
				Action95: durationPercentile(action, 95), EnterMS: float64(enter) / float64(time.Millisecond),
			}
			m.IntervalAllocations = m.Device.Allocated - before.Allocated
			m.IntervalFrees = m.Device.Freed - before.Freed
			m.count(h.Drawings.WorldBatches(view, 0))
			if l := grid.LayerFor(actors["Marsh"]); l != nil {
				s := l.Stats()
				m.Stream = &s
			}
			if name == "Platformer" {
				s := h.Physics2D().Stats()
				m.Physics = &s
			}
			result.Passes = append(result.Passes, m)
			if idx == 0 {
				img, err := captureScreenshotImage(h)
				must(err)
				if img.Bounds().Dx() != result.Width || img.Bounds().Dy() != result.Height {
					panic(img.Bounds())
				}
				must(writeScreenshotImage(img, out+".png"))
			}
			run(idx + 1)
		}
		tick()
	}
	run(0)
}
