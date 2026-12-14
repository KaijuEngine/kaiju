package rendering

import "testing"

func TestShadowRecordingQueue(t *testing.T) {
	g := &GPUDevice{}
	g.static.shader = &Shader{}
	r := &g.static.casters.recording
	// Hold the worker until the render thread has overwritten the shared
	// scratch for all cascades. This also exercises the queue on small CPUs.
	r.work = make(chan *shadowRecordJob, MaxCascades+1)
	s := &g.Painter.drawScratch
	s.begin(2, 0)
	draws := []ShaderDraw{{instanceGroups: make([]DrawInstanceGroup, 64)}, {}}
	var passes [MaxCascades]RenderPass
	var materials [MaxCascades]Material
	for i, name := range []string{"light_offscreen", "light_offscreen_csm1", "light_offscreen_csm2"} {
		passes[i].construction.Name = name
		materials[i].Shader = &Shader{pipelineInfo: &ShaderPipelineDataCompiled{}}
		s.active[0], s.materials[0] = true, &materials[i]
		// Default groups are world-only. The UI mask and empty push
		// constants let the real worker traverse them without Vulkan calls.
		if !r.enqueue(g, &passes[i], draws, RenderViewFrame{}, RenderLayerUI) {
			t.Fatalf("cascade %d was not queued", i)
		}
	}
	if r.enqueue(g, &passes[0], draws, RenderViewFrame{}, RenderLayerUI) {
		t.Fatal("queued more work than available scratch slots")
	}
	clear(s.active)
	clear(s.materials)
	if r.count != len(passes) || len(r.work) != r.count {
		t.Fatalf("queued %d of %d jobs", len(r.work), len(passes))
	}
	for i := range passes {
		job := <-r.work
		if job != &r.jobs[i] || job.pass != &passes[i] || job.scratch.cascade != i ||
			!job.scratch.active[0] || job.scratch.materials[0] != &materials[i] || job.mask != RenderLayerUI {
			t.Fatalf("cascade %d lost its position or draw inputs", i)
		}
		r.work <- job
	}
	work := r.work
	done := make(chan struct{})
	r.done = done
	go runShadowRecorder(g, work, done)
	// With an unbuffered completion channel, the worker can only pull
	// the next job after this one has finished. Leave one for stop to drain.
	for range len(passes) - 1 {
		if _, ok := <-done; !ok {
			t.Fatal("worker stopped before completing its jobs")
		}
	}
	r.stop()
	if _, ok := <-done; ok || len(work) != 0 || r.work != nil || r.done != nil {
		t.Fatal("shutdown did not drain the queue and join the worker")
	}
	r.stop()
}

func TestShadowRecordingFallback(t *testing.T) {
	g := &GPUDevice{}
	g.static.shader = &Shader{}
	r := &g.static.casters.recording
	r.work = make(chan *shadowRecordJob, 1)
	s := &g.Painter.drawScratch
	s.begin(1, 0)
	s.active[0], s.materials[0] = true, &Material{Shader: &Shader{}}
	draws := []ShaderDraw{{instanceGroups: make([]DrawInstanceGroup, 64)}}
	pass := &RenderPass{}
	pass.construction.Name = "light_offscreen"
	var view RenderViewFrame
	reject := func(reason string) {
		t.Helper()
		if r.enqueue(g, pass, draws, view, RenderLayerWorld) || r.count != 0 || len(r.work) != 0 {
			t.Fatalf("queued a shadow pass with %s", reason)
		}
	}
	view.Options.Target = &RenderTarget{}
	reject("an offscreen target")
	view.Options.Target = nil
	pass.queries.slot = &gpuStatisticsSlot{}
	reject("active pipeline statistics")
	pass.queries.slot = nil
	g.passes.shadowPatches.count = 2
	reject("multiple patches")
	g.passes.shadowPatches.count = 0
	g.passes.shadowFailed = true
	reject("failed preparation")
	g.passes.shadowFailed = false
	s.active[0] = false
	reject("no active draws")
	s.active[0] = true
	r.work = nil
	t.Setenv("KAIJU_SHADOW_PARALLEL", "0")
	reject("parallel recording disabled")
	if !r.disabled || r.work != nil || r.done != nil {
		t.Fatal("disabled recorder started a worker")
	}
}
