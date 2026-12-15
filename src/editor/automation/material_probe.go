// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"slices"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

var probeMethods = []method{
	table("material.probe", session.Read, "kaiju.material.probe{x=192,y=192,width=384,height=384} measures the nearest surviving fragment, linear HDR and composed display pixel. Top-left coordinates. Optional origin='nodes/call/function/node', mesh, time, rig, exposure, preset, variation, revision or differences=true.", materialProbe),
	table("material.trace", session.Read, "kaiju.material.trace{origin='nodes/baseColor'} returns optimized paths and source dependencies. Omit origin to list selectable paths.", materialTrace),
	table("material.gpu_profile", session.Read, "kaiju.material.gpu_profile{frames=30} measures an isolated production Vulkan replay. Optional mesh, width, height, rig, exposure, time, variation or preset.", materialProbe),
	table("material.overdraw", session.Read, "kaiju.material.overdraw{} reports depth-disabled fragment coverage. Capture studio with overdraw=true for the heatmap.", materialProbe),
}

type StudioJob struct {
	Frame                 StudioFrame
	Points                []image.Point
	Origin                string
	Frames                int
	Coverage, Differences bool
}

type StudioResult struct {
	Probes     []ms.ProbeResult
	Profile    ms.GPUProfile
	Image      *image.RGBA
	Statistics Args
}

func traceInstruction(s ms.State, origin string) (m.Instruction, []string, error) {
	p, err := m.Compile(s.Doc)
	if err != nil {
		return m.Instruction{}, nil, err
	}
	for _, mod := range p.Modules {
		if mod.Stage == m.Fragment {
			id, paths, err := mod.Trace(origin)
			if err != nil {
				return m.Instruction{}, nil, err
			}
			v := mod.Instructions[id]
			return v, paths[len(v.Origins):], nil
		}
	}
	return m.Instruction{}, nil, errors.New("no mesh fragment stage")
}

func materialTrace(b *batch, name string, a Args) (any, error) {
	if err := materialOptions(name, a, "origin", "preset", "variation", "path", "id", "revision"); err != nil {
		return nil, err
	}
	d, err := b.resolveMaterial(a)
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	result := Args{"revision": ms.Revision(d.State)}
	if a["origin"] != nil {
		origin, _ := a["origin"].(string)
		ins, paths, err := traceInstruction(d.State, origin)
		if err != nil {
			return nil, err
		}
		result["operation"], result["type"], result["origins"], result["dependencies"] = ins.Op, string(ins.Type), ins.Origins, paths
	} else {
		p, err := m.Compile(d.State.Doc)
		if err != nil {
			return nil, err
		}
		var values []Args
		for _, mod := range p.Modules {
			if mod.Stage != m.Fragment {
				continue
			}
			for _, v := range mod.Instructions {
				if len(v.Origins) > 0 {
					values = append(values, Args{"operation": v.Op, "type": string(v.Type), "origins": v.Origins})
				}
			}
		}
		result["values"] = values
	}
	return result, nil
}

func studioFrame(a Args, rev string) (StudioFrame, error) {
	f := StudioFrame{Revision: rev, Width: 960, Height: 540, Mesh: "sphere", Model: matrix.Mat4Identity(), Eye: matrix.Vec3{0, 0, 3.85}, Up: matrix.Vec3Up(), FOV: 40, Near: .05, Far: 1000, Lighting: authoring.StudioLighting()}
	rig := "studio"
	exposure := matrix.Float(1)
	for k, p := range map[string]any{"width": &f.Width, "height": &f.Height, "mesh": &f.Mesh, "rig": &rig, "exposure": &exposure, "time": &f.Time, "eye": &f.Eye, "lookAt": &f.At} {
		if v, ok := a[k]; ok {
			if err := materialDecode(v, p); err != nil {
				return f, fmt.Errorf("%s: %w", k, err)
			}
		}
	}
	if f.Eye.Subtract(f.At).Cross(f.Up).Length() < 1e-6 {
		return f, errors.New("invalid inspection camera")
	}
	if f.Width < 64 || f.Height < 64 || f.Width > 4096 || f.Height > 4096 || !(f.Time >= 0 && f.Time <= 86400) {
		return f, errors.New("expected 64..4096 pixels per side and time in [0,86400]")
	}
	f.Fit = a["eye"] == nil && a["lookAt"] == nil
	var err error
	f.Sky, err = authoring.StudioEnvironment(rig, exposure, 0)
	return f, err
}

func materialProbe(b *batch, name string, a Args) (any, error) {
	allowed := []string{"path", "id", "preset", "variation", "revision", "width", "height", "rig", "mesh", "exposure", "time", "eye", "lookAt"}
	switch name {
	case "material.probe":
		allowed = append(allowed, "x", "y", "origin", "differences")
	case "material.gpu_profile":
		allowed = append(allowed, "frames")
	}
	if err := materialOptions(name, a, allowed...); err != nil {
		return nil, err
	}
	d, err := b.resolveMaterial(a)
	if err != nil {
		return nil, err
	}
	if err = materialRevision(a, d); err != nil {
		return nil, err
	}
	state := d.previewState()
	f, err := studioFrame(a, ms.Revision(state))
	if err != nil {
		return nil, err
	}
	if a["mesh"] == nil && b.studio.mesh != "" {
		f.Mesh = b.studio.mesh
	}
	attached := b.live && d.fromCurrent
	for _, key := range []string{"mesh", "width", "height", "rig", "exposure", "eye", "lookAt", "time"} {
		if a[key] != nil {
			attached = false
		}
	}
	if attached {
		raw, e := b.a.Invoke(b.ctx, "material.snapshot", nil)
		if e != nil {
			return nil, e
		}
		f = raw.(StudioFrame)
		if f.Revision != d.displayRevision {
			return nil, errors.New("Studio changed, refresh the current draft")
		}
		f.Revision = ms.Revision(state)
	} else if _, err = studioMesh(b.doc, f.Mesh); err != nil {
		return nil, err
	}
	j := StudioJob{Frame: f, Coverage: name == "material.overdraw"}
	if name == "material.gpu_profile" {
		j.Frames = 30
		if a["frames"] != nil {
			if err = materialDecode(a["frames"], &j.Frames); err != nil || j.Frames < 1 {
				return nil, errors.New("expected 1..240 frames")
			}
		}
	} else if !j.Coverage {
		point := image.Pt(f.Width/2, f.Height/2)
		for k, p := range map[string]any{"x": &point.X, "y": &point.Y, "origin": &j.Origin, "differences": &j.Differences} {
			if v, ok := a[k]; ok {
				if err := materialDecode(v, p); err != nil {
					return nil, err
				}
			}
		}
		j.Points = []image.Point{point}
	}
	if b.doc.Files == nil {
		return nil, errors.New("material diagnostics require a project")
	}
	result, err := RunStudioJob(b.ctx, b.doc.Files.Root.Name(), state, j)
	if err != nil {
		return nil, err
	}
	if attached {
		raw, e := b.a.Invoke(b.ctx, "material.snapshot", nil)
		if e != nil {
			return nil, e
		}
		now := raw.(StudioFrame)
		if !f.Frozen {
			now.Time = f.Time
		}
		now.Revision = ms.Revision(state)
		if raw.(StudioFrame).Revision != d.displayRevision || now != f {
			return nil, errors.New("preview changed while inspecting")
		}
	}
	report := result.Statistics
	report["revision"], report["mesh"], report["time"], report["width"], report["height"] = ms.Revision(d.State), f.Mesh, f.Time, f.Width, f.Height
	if len(result.Probes) > 0 {
		if err := materialDecode(result.Probes[0], &report); err != nil {
			return nil, err
		}
		report["x"], report["y"] = j.Points[0].X, j.Points[0].Y
	}
	return report, nil
}

func studioRequest(root string, raw []byte, replay *studioReplay, frames int) productionRequest {
	f := replay.Frame
	shot := studioShot{Material: raw, Sky: f.Sky, Time: &f.Time, Replay: replay}
	return productionRequest{Root: root, Profile: f.Lighting, Eye: f.Eye, At: f.At, Up: f.Up, FOV: f.FOV, Width: f.Width, Height: f.Height, Frames: frames, Settle: 8, Studio: &shot}
}

// RunStudioJob always uses an isolated production worker, including when
// invoked by the editor. Timings never include draws from unrelated views.
func RunStudioJob(ctx context.Context, root string, s ms.State, j StudioJob) (StudioResult, error) {
	var result StudioResult
	f := j.Frame
	if f.Width < 64 || f.Height < 64 || f.Width > 4096 || f.Height > 4096 || f.Width*f.Height > 4200000 || !(f.Time >= 0 && f.Time <= 86400) {
		return result, errors.New("expected 64..4096 pixels per side, up to 4.2 MP and time in [0,86400]")
	}
	if f.Revision != ms.Revision(s) {
		return result, errors.New("stale material revision")
	}
	if j.Frames < 0 || j.Frames > 240 || len(j.Points) > 1024 || j.Frames == 0 && !j.Coverage && len(j.Points) == 0 {
		return result, errors.New("expected 1..1024 points or 1..240 timing frames")
	}
	for _, p := range j.Points {
		if !p.In(image.Rect(0, 0, f.Width, f.Height)) {
			return result, errors.New("point outside the preview")
		}
	}
	var value m.Instruction
	var deps []string
	var err error
	if j.Origin != "" {
		value, deps, err = traceInstruction(s, j.Origin)
		if err != nil {
			return result, err
		}
	}
	opt := authoring.StudioOptions(s, "replay")
	opt.Picking, opt.Skinned, opt.CastShadows = false, false, false
	data, err := authoring.BuildStudio(ctx, s.Doc, opt)
	if err != nil {
		return result, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return result, err
	}
	replay := studioReplay{Frame: f, Points: j.Points, Coverage: j.Coverage, Masked: s.Blend == "masked"}
	var fragment m.Module
	if j.Frames == 0 {
		opt.ID = "probe"
		opt.Diagnostic = &m.DiagnosticOutput{Origin: j.Origin, Coverage: j.Coverage}
		diag, err := authoring.BuildStudio(ctx, s.Doc, opt)
		if err != nil {
			return result, err
		}
		replay.Diagnostic, err = json.Marshal(diag)
		if err != nil {
			return result, err
		}
		p, err := m.Compile(s.Doc)
		if err != nil {
			return result, err
		}
		replay.Scene = slices.Contains(p.Reflection.Requirements, m.SceneColor) || slices.Contains(p.Reflection.Requirements, m.SceneDepth)
		for _, mod := range p.Modules {
			if mod.Stage == m.Fragment {
				fragment = mod
				break
			}
		}
	}
	req := studioRequest(root, raw, &replay, max(1, j.Frames))
	capture, err := runProduction(ctx, req)
	if err != nil {
		return result, err
	}
	out := capture.Data.(Args)
	result.Statistics = Args{"renderer": "Vulkan"}
	if j.Frames > 0 {
		err = materialDecode(out["gpu"], &result.Profile)
		result.Statistics["measurement"] = "Isolated preview frame and overlapping pass samples in milliseconds, after 12 warmup frames"
		if err == nil {
			err = materialDecode(result.Profile, &result.Statistics)
		}
		return result, err
	}
	img, err := png.Decode(bytes.NewReader(capture.PNG))
	if err != nil {
		return result, err
	}
	result.Image = image.NewRGBA(img.Bounds())
	draw.Draw(result.Image, img.Bounds(), img, image.Point{}, draw.Src)
	if j.Coverage {
		for _, k := range []string{"coveredPixels", "maxCoverage", "fragmentCoverage"} {
			result.Statistics[k] = out[k]
		}
		result.Statistics["measurement"] = "Depth-disabled fragment coverage after discard, saturates at 2048"
		return result, nil
	}
	if err = materialDecode(out["probes"], &result.Probes); err != nil {
		return result, err
	}
	if len(result.Probes) != len(j.Points) {
		return result, errors.New("unexpected probe count")
	}
	result.Statistics["measurement"] = "Nearest surviving fragment before composition. Display is normalized composed RGBA. Layer differences are signed display changes."
	for i := range result.Probes {
		p := &result.Probes[i]
		sample := j.Points[i]
		p.Display = displayAt(result.Image, sample)
		if !p.Hit {
			continue
		}
		p.Origin, p.Origins, p.Dependencies, p.Type = j.Origin, value.Origins, deps, string(value.Type)
		switch value.Type {
		case m.Float, m.Int, m.Bool:
			p.Value = p.Value[:1]
		case m.Vec2, m.UV:
			p.Value = p.Value[:2]
		case "":
			p.Value = nil
		case m.Surface, m.Vec4:
		default:
			p.Value = p.Value[:3]
		}
	}
	if j.Differences && slices.ContainsFunc(result.Probes, func(p ms.ProbeResult) bool { return p.Hit }) {
		replay.Diagnostic = nil
		opt.Diagnostic = nil
		layers := ms.Layers(s.Doc)
		solo := slices.ContainsFunc(layers, func(l ms.Layer) bool { return l.Solo })
		for _, l := range layers {
			if !l.Enabled || l.Amount == 0 || solo && !l.Solo {
				continue
			}
			path := "nodes/" + l.ID
			// A completely folded layer still has an editable graph path.
			// Trace the retained inputs when the optimizer kept its result.
			id, dependencies, traceErr := fragment.Trace(path)
			if traceErr == nil {
				dependencies = dependencies[len(fragment.Instructions[id].Origins):]
			}
			alt := s.Clone()
			l.Amount = 0
			if err := ms.SetLayer(&alt.Doc, l); err != nil {
				return result, err
			}
			data, err := authoring.BuildStudio(ctx, alt.Doc, opt)
			if err != nil {
				return result, err
			}
			req.Studio.Material, err = json.Marshal(data)
			if err != nil {
				return result, err
			}
			control, err := runProduction(ctx, req)
			if err != nil {
				return result, err
			}
			img, err := png.Decode(bytes.NewReader(control.PNG))
			if err != nil {
				return result, err
			}
			for i := range result.Probes {
				p := &result.Probes[i]
				if p.Hit {
					p.Differences = append(p.Differences, ms.LayerDifference{Layer: l.ID, Path: path, Dependencies: dependencies, DisplayDelta: p.Display.Subtract(displayAt(img, j.Points[i]))})
				}
			}
		}
	}
	return result, nil
}

func displayAt(img image.Image, p image.Point) matrix.Vec4 {
	r, g, b, a := img.At(p.X, p.Y).RGBA()
	return matrix.Vec4{matrix.Float(r) / 65535, matrix.Float(g) / 65535, matrix.Float(b) / 65535, matrix.Float(a) / 65535}
}

// StudioEvaluationFrame is shared by image comparisons and GPU benchmarks.
func StudioEvaluationFrame(s ms.State, width, height int, mesh string, seconds matrix.Float, rig string, exposure matrix.Float) (StudioFrame, error) {
	if mesh == "" {
		mesh = "sphere"
	}
	return studioFrame(Args{"width": width, "height": height, "mesh": mesh, "time": seconds, "rig": rig, "exposure": exposure}, ms.Revision(s))
}

// StudioThumbnail renders the uninstrumented material at a fixed instant
// so comparisons across jobs share the same lighting and shader clock.
func StudioThumbnail(ctx context.Context, root string, s ms.State, width, height int, mesh string, seconds matrix.Float, rig string, exposure matrix.Float) (*image.RGBA, error) {
	f, err := StudioEvaluationFrame(s, width, height, mesh, seconds, rig, exposure)
	if err != nil {
		return nil, err
	}
	if width < 64 || height < 64 || width > 4096 || height > 4096 || width*height > 4200000 || !(seconds >= 0 && seconds <= 86400) {
		return nil, errors.New("invalid thumbnail size or shader time")
	}
	opt := authoring.StudioOptions(s, "thumbnail")
	opt.Picking, opt.Skinned, opt.CastShadows = false, false, false
	data, err := authoring.BuildStudio(ctx, s.Doc, opt)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	req := studioRequest(root, raw, &studioReplay{Frame: f}, 1)
	result, err := runProduction(ctx, req)
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(result.PNG))
	if err != nil {
		return nil, err
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, img.Bounds(), img, image.Point{}, draw.Src)
	return rgba, nil
}
