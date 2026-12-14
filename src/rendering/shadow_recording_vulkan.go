package rendering

import (
	"os"
	"runtime"
	"unsafe"
)

// Record in pass order. A single recorder can overlap depth draws
// with preparation of the following cascade without fragmenting the draws
// into additional secondary buffers. Each secondary owns a separate pool.
type shadowRecording struct {
	work     chan *shadowRecordJob
	done     chan struct{}
	jobs     [MaxCascades]shadowRecordJob
	count    int
	disabled bool
}

type shadowRecordJob struct {
	pass    *RenderPass
	view    RenderViewFrame
	mask    RenderLayerMask
	draws   []ShaderDraw
	scratch vulkanDrawScratch
	streams int
}

func (r *shadowRecording) enqueue(g *GPUDevice, pass *RenderPass, draws []ShaderDraw, view RenderViewFrame, mask RenderLayerMask) bool {
	// Only the paged swapchain cascades have an unambiguous lifetime
	// through finishShadowClassification. Keep query scopes, replays and
	// custom passes on the ordinary synchronous path.
	if r.disabled || g.static.shader == nil || view.Target() != nil || pass.queries.slot != nil ||
		pass.construction.depthPyramid || pass.continuation != nil || len(pass.subpasses) != 0 ||
		g.passes.shadowPatches.count > 1 || r.count == len(r.jobs) || g.passes.shadowFailed {
		return false
	}
	cascade, ok := shadowCascadeIndex(pass.construction.Name)
	if !ok {
		return false
	}
	src := &g.Painter.drawScratch
	groups := 0
	for i := range draws {
		if src.active[i] {
			if src.materials[i].Shader.RenderId.maskedShadingPipeline.IsValid() {
				return false
			}
			groups += len(draws[i].instanceGroups)
		}
	}
	if groups < 64 {
		return false
	}
	if r.work == nil {
		if runtime.GOMAXPROCS(0) < 3 || os.Getenv("KAIJU_SHADOW_PARALLEL") == "0" {
			r.disabled = true
			return false
		}
		r.work = make(chan *shadowRecordJob, MaxCascades)
		r.done = make(chan struct{}, MaxCascades)
		go runShadowRecorder(g, r.work, r.done)
	}
	job := &r.jobs[r.count]
	r.count++
	job.pass, job.view, job.mask, job.draws = pass, view, mask, draws
	job.streams = 0
	job.scratch.cascade = cascade
	job.scratch.active = append(job.scratch.active[:0], src.active...)
	job.scratch.materials = append(job.scratch.materials[:0], src.materials...)
	r.work <- job
	return true
}

func runShadowRecorder(g *GPUDevice, work <-chan *shadowRecordJob, done chan<- struct{}) {
	defer close(done)
	for job := range work {
		s := &job.scratch
		cmd := job.pass.activeSecondaryCommand().buffer
		for i, active := range s.active {
			if active {
				g.recordInstanceRange(s, &job.streams, cmd, false, job.draws[i].instanceGroups,
					nil, s.materials[i].Shader, unsafe.Pointer(&s.cascade), job.view, job.mask, 0, 0)
			}
		}
		done <- struct{}{}
	}
}

// The one worker completes in FIFO order. Join before the next pass can
// change classification headers, publish statistics or reuse view state.
func (r *shadowRecording) finish(g *GPUDevice) {
	for i := range r.count {
		<-r.done
		job := &r.jobs[i]
		job.pass.ExecuteSecondaryCommands()
		job.pass.endSubpasses(g, job.view)
		g.static.pages.stats.ShadowStreamDraws += job.streams
		clear(job.scratch.materials)
		job.pass, job.view, job.draws = nil, RenderViewFrame{}, nil
	}
	r.count = 0
}

func (r *shadowRecording) stop() {
	if r.work != nil {
		close(r.work)
		for range r.done {
		}
		r.work, r.done = nil, nil
	}
}
