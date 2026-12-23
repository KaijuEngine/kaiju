package editor

import (
	"context"
	"errors"
	"slices"

	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/rendering"
)

// Sample completed timestamp queries. The editor can be running a profiler
// already, so leave its render-thread capture buffer and enabled flag alone.
func (l *liveAdapter) profileGPU(ctx context.Context, a session.Args, vfx bool) (session.Args, error) {
	opts := struct {
		Frames, Settle int
		Budgets        session.Args
	}{Frames: 30, Settle: 4}
	if err := renderdiag.Decode(a, &opts); err != nil {
		return nil, err
	}
	if vfx && (a["settle"] != nil || a["budgets"] != nil) {
		return nil, errors.New("VFX profiling accepts frames only")
	}
	if err := renderdiag.CheckBudgets(opts.Budgets); err != nil {
		return nil, err
	}
	n := opts.Frames
	if n < 1 || n > 240 {
		return nil, errors.New("expected frames between 1 and 240")
	}
	device, err := l.main(ctx, func() (any, error) {
		if _, ok := l.ed.currentWorkspace.(*vfx_workspace.Workspace); vfx && !ok {
			return nil, errors.New("open the VFX workspace first")
		}
		return l.ed.host.Window.GpuInstance.PrimaryDevice(), nil
	})
	if err != nil {
		return nil, err
	}
	gpu := device.(*rendering.GPUDevice)
	var samples []rendering.GPUFrameTiming
	var diagnostics session.Args
	var skipped uint64
	if !vfx {
		var rays []rendering.RayTracingStats
		samples, rays, err = renderdiag.LiveFrames(ctx, l.ed.host, opts.Settle, n)
		if err != nil {
			return nil, err
		}
		diagnostics, err = renderdiag.Report(samples, rays, opts.Budgets)
		if err != nil {
			return nil, err
		}
	} else {
		stop := gpu.ObserveGPUTiming()
		defer stop()
		seq := gpu.GPUTiming().Sequence

		// Ignore frames already in flight when the requested preview was opened.
		warmup := 4
		for polls := 0; len(samples) < int(n); polls++ {
			if polls > int(n)*4+60 {
				return nil, errors.New("no fresh GPU timestamps, check graphics queue support")
			}
			if _, err = l.main(ctx, func() (any, error) {
				if _, ok := l.ed.currentWorkspace.(*vfx_workspace.Workspace); vfx && !ok {
					return nil, errors.New("VFX workspace closed during profiling")
				}
				return nil, nil
			}); err != nil {
				return nil, err
			}
			s := gpu.GPUTiming()
			if s.Sequence <= seq {
				continue
			}
			gap := s.Sequence - seq - 1
			seq = s.Sequence
			if warmup > 0 {
				warmup--
				continue
			}
			samples = append(samples, s)
			skipped += gap
		}
	}
	var probes, upload, skyBytes int
	pages, full, cached, deferred := 0, 0, 0, 0
	frames := make([]int64, 0, n)
	passes := map[string][]int64{}
	var vfxWork rendering.GPUInvocationCounts
	statsFrames := 0
	dropped := 0
	for i := range samples {
		s := &samples[i]
		frames = append(frames, s.Duration.Nanoseconds())
		probes += s.Skylight.Updated
		upload += s.Skylight.UploadedBytes
		skyBytes = max(skyBytes, s.Skylight.BufferBytes)
		pages += s.ShadowPagesUpdated
		full += s.FullCascades
		for _, c := range s.ShadowCache {
			cached += int(c.Cached)
			deferred += int(c.Deferred)
		}
		dropped += s.Dropped
		if s.Statistics.Supported && s.Statistics.Dropped == 0 {
			vfxWork = vfxWork.Add(s.Statistics.VFX)
			statsFrames++
		}
		for _, p := range s.Passes[:s.Count] {
			passes[p.Name] = append(passes[p.Name], p.Duration.Nanoseconds())
		}
	}
	summarize := func(samples []int64) session.Args {
		slices.Sort(samples)
		return session.Args{"samples": len(samples), "p50Ns": samples[(len(samples)-1)/2], "p95Ns": samples[(len(samples)*95-1)/100]}
	}
	report := session.Args{}
	for key, samples := range passes {
		report[key] = summarize(samples)
	}
	result := session.Args{"frame": summarize(frames), "passes": report, "skippedFrames": skipped, "droppedPasses": dropped,
		"measurement": "Completed GPU timestamps across editor views. Passes may overlap. Shared transparency includes non-VFX draws."}
	if !vfx {
		for k, v := range diagnostics {
			result[k] = v
		}
		result["capabilities"] = gpu.RayTracingCapabilities()
		result["rayTracing"] = automation.RayTracingReport(gpu)
		surface, err := l.main(ctx, func() (any, error) {
			kind, ok := l.ed.stageView.ActiveViewportKind()
			if !ok {
				return automation.SurfaceGIReport(nil), nil
			}
			return automation.SurfaceGIReport(l.ed.stageView.ViewportRenderView(kind)), nil
		})
		if err != nil {
			return nil, err
		}
		result["surfaceGI"] = surface
		result["measurement"] = "Completed GPU timestamps across editor views. Shadow counters are totals for sampled frames."
		result["skyUpdated"], result["skyUploadBytes"], result["skyBufferBytes"] = probes, upload, skyBytes
		result["pages"], result["fullCascades"], result["cachedCascades"], result["deferredCascades"] = pages, full, cached, deferred
	} else if statsFrames != 0 {
		result["vfxInvocations"] = session.Args{
			"frames": statsFrames, "verticesPerFrame": vfxWork.Vertex / uint64(statsFrames),
			"fragmentsPerFrame": vfxWork.Fragment / uint64(statsFrames),
		}
	}
	return result, nil
}
