package aidriver

import (
	"errors"
	"fmt"
	"runtime"

	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

var lightingOperations = []session.Operation{
	{Name: "render.regression", Effect: session.Read, Bind: true, Usage: renderdiag.RegressionHelp},
	{Name: "render.settings", Effect: session.Read, Bind: true, Usage: "kaiju.render.settings{} returns the default game view's effective lighting profile, platform, preview state and latest rayTracing dispatch counters. legacy=true means the game uses camera and code defaults."},
	{Name: "render.capabilities", Effect: session.Read, Bind: true, Usage: "kaiju.render.capabilities{} reports the running device's ray tracing support, enabled features, active backend and fallback reason."},
	{Name: "render.configure", Effect: session.Command, Bind: true, Usage: "kaiju.render.configure{rayTracing={quality='advanced',backend='auto',globalIllumination=true,reflections=true}} changes the current game view immediately without saving. Also accepts preset, shadows, skylight, atmosphere, reflections and post. Code-only views start from balanced. A game must reserve features at launch. Use render.reset{} to restore."},
	{Name: "render.reset", Effect: session.Command, Bind: true, Usage: "kaiju.render.reset{} restores lighting from before this session's first live patch, unless the game has replaced it."},
	{Name: "render.profile", Effect: session.Read, Bind: true, Usage: "kaiju.render.profile{frames=30,settle=4,budgets={recordMaxMS=6}} measures 1..240 successful presentations after 0..240 settle frames. Reports per-frame CPU, GPU and ray tracing counters, percentiles and budget checks."},
}

func (b *batch) render(name string, a session.Args) (any, error) {
	if name == "render.regression" {
		return renderdiag.Regression(a, b.render)
	}
	h := b.d.host
	if name == "render.profile" {
		opts := struct {
			Frames, Settle int
			Budgets        session.Args
		}{Frames: 30, Settle: 4}
		if err := renderdiag.Decode(a, &opts); err != nil {
			return nil, err
		}
		if err := renderdiag.CheckBudgets(opts.Budgets); err != nil {
			return nil, err
		}
		samples, rays, err := renderdiag.LiveFrames(b.ctx, h, opts.Settle, opts.Frames)
		if err != nil {
			return nil, err
		}
		return renderdiag.Report(samples, rays, opts.Budgets)
	}
	if name != "render.configure" && len(a) > 0 {
		return nil, fmt.Errorf("%s accepts no options in a game", name)
	}
	type result struct {
		data any
		err  error
	}
	reply, err := dispatch(b.ctx, h, func(ch chan result) {
		if h.Window == nil || h.Window.GpuInstance == nil || !h.Window.GpuInstance.IsValid() {
			ch <- result{err: errors.New("game renderer is unavailable")}
			return
		}
		device := h.Window.GpuInstance.PrimaryDevice()
		data, err := b.d.renderOnMain(name, a, device)
		ch <- result{data, err}
	})
	if err != nil {
		return nil, err
	}
	return reply.data, reply.err
}

func (d *driver) renderOnMain(name string, a session.Args, device *rendering.GPUDevice) (any, error) {
	if name == "render.capabilities" {
		return device.RayTracingCapabilities(), nil
	}
	view, ok := d.host.RenderViews.Default()
	if !ok {
		return nil, errors.New("game has no default render view")
	}
	switch name {
	case "render.configure":
		if len(a) == 0 {
			return nil, errors.New("supply a lighting preset or settings to patch")
		}
		base := view.Lighting()
		if base.MemoryMiB == 0 {
			base = lighting.Default().Default
		}
		next, err := renderdiag.Patch(base, a)
		if err != nil {
			return nil, err
		}
		if _, explicit := a["rayTracing"]; explicit || next.RayTracing != base.RayTracing {
			if err := checkGameRays(next.RayTracing, device.RayTracingCapabilities()); err != nil {
				return nil, err
			}
		}
		if err := d.lighting.Apply(view, next); err != nil {
			return nil, err
		}
		return renderdiag.Settings(next), nil
	case "render.reset":
		d.lighting.Reset(view)
	}
	p := view.Lighting()
	return session.Args{"platform": runtime.GOOS, "effective": renderdiag.Settings(p), "preview": d.lighting.Active(view), "legacy": p.MemoryMiB == 0, "rayTracing": renderdiag.Rays(device)}, nil
}

// Device features and which geometry to capture are chosen at startup.
// Reject impossible changes before committing any part of a live patch.
func checkGameRays(r lighting.RayTracing, c rendering.RayTracingCapabilities) error {
	switch {
	case c.Forced:
		return errors.New("KAIJU_RAY_TRACING overrides the game profile, relaunch without it to edit rays")
	case !r.Enabled:
		return nil
	case !c.DeviceEnabled:
		return fmt.Errorf("ray tracing unavailable on this device, check render.capabilities and startup settings (%s)", c.FallbackReason)
	case (r.Reflections || r.GlobalIllumination) && !c.IndirectEnabled:
		return errors.New("relaunch with reflections or GI enabled to reserve indirect material capture")
	case (r.Reflections || r.GlobalIllumination) && r.Backend == lighting.RayBackendPipeline && !c.PipelineEnabled:
		return errors.New("dedicated ray pipeline unavailable, choose backend='query' or 'auto'")
	case (r.DirectionalShadows || r.LocalShadows) && !c.ProductionEnabled:
		return errors.New("relaunch with production shadows enabled")
	case r.Foliage && !c.FoliageEnabled:
		return errors.New("foliage capture unavailable, disable foliage or relaunch with foliage support")
	}
	return nil
}
