// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"context"
	"errors"
	"image"
	"slices"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/matrix"
)

type diagnosticJobs struct{ cancel context.CancelFunc }

func (w *Workspace) cancelDiagnostics() {
	if w.diagnostics.cancel != nil {
		w.diagnostics.cancel()
		w.diagnostics.cancel = nil
	}
}

func (w *Workspace) DiagnosticSnapshot() (automation.StudioFrame, error) {
	p := &w.preview
	var f automation.StudioFrame
	if !w.active || w.previewStatus() != "Live" || p.live == nil || p.view == nil || p.shape == nil || p.camera == nil || p.panel == nil {
		return f, errors.New("wait for the live material preview")
	}
	if p.pinned != nil || w.soloID != "" {
		return f, errors.New("release Compare and node preview before sampling")
	}
	o := p.view.Options()
	if !o.SkyLightOnly {
		return f, errors.New("use a Studio, Daylight or Night rig for isolated measurements")
	}
	clock := o.ShaderTime
	if !o.OverrideShaderTime {
		clock = matrix.Float(w.Host.Runtime())
	}
	size := p.panel.Layout().PixelSize()
	mesh := p.replayMesh()
	return automation.StudioFrame{
		Revision: ms.Revision(w.previewSource()), Mesh: mesh, Model: p.live.data.Base().Model(),
		Eye: p.camera.Position(), At: p.camera.LookAt(), Up: p.camera.Up(), FOV: 40,
		Near: matrix.Float(p.camera.NearPlane()), Far: matrix.Float(p.camera.FarPlane()), Time: clock,
		Width: int(size[0]), Height: int(size[1]), Lighting: o.Lighting, Sky: o.Sky, Palette: p.motion.palette, Playing: p.motion.playing && !w.surfaceTool(), Board: !p.hideGround, Frozen: o.OverrideShaderTime,
	}, nil
}

func (w *Workspace) runDiagnostic(j automation.StudioJob, done func(automation.StudioResult, error)) {
	w.cancelDiagnostics()
	snapshot, err := w.DiagnosticSnapshot()
	if err != nil {
		done(automation.StudioResult{}, err)
		return
	}
	j.Frame = snapshot
	s := w.previewSource().Clone()
	ctx, cancel := context.WithCancel(context.Background())
	w.diagnostics.cancel = cancel
	host, root := w.Host, w.ed.ProjectFileSystem().Root.Name()
	go func() {
		result, err := automation.RunStudioJob(ctx, root, s, j)
		if ctx.Err() != nil {
			return
		}
		host.RunOnMainThread(func() {
			if ctx.Err() != nil {
				return
			}
			w.cancelDiagnostics()
			current, e := w.DiagnosticSnapshot()
			if !snapshot.Frozen {
				current.Time = snapshot.Time
			}
			if err == nil && (e != nil || current != snapshot) {
				err = errors.New("the preview changed during measurement, please repeat the gesture")
				result = automation.StudioResult{}
			}
			done(result, err)
		})
	}()
}

func (w *Workspace) RequestProbe(x, y int, origin string, done func(ms.ProbeResult, error)) {
	w.runDiagnostic(automation.StudioJob{Points: []image.Point{image.Pt(x, y)}, Origin: origin, Differences: true}, func(r automation.StudioResult, err error) {
		if err != nil {
			done(ms.ProbeResult{}, err)
			return
		}
		done(r.Probes[0], nil)
	})
}

func (w *Workspace) RequestSurfaceStroke(points []image.Point, done func([]ms.ProbeResult, error)) {
	w.runDiagnostic(automation.StudioJob{Points: slices.Clone(points)}, func(r automation.StudioResult, err error) { done(r.Probes, err) })
}

func (w *Workspace) RequestProfile(frames int, done func(ms.GPUProfile, error)) {
	w.runDiagnostic(automation.StudioJob{Frames: frames}, func(r automation.StudioResult, err error) { done(r.Profile, err) })
}

func (w *Workspace) RequestOverdraw(done func(*image.RGBA, error)) {
	w.runDiagnostic(automation.StudioJob{Coverage: true}, func(r automation.StudioResult, err error) { done(r.Image, err) })
}
