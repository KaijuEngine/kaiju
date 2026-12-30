// Copyright (c) 2015-present Brent Farris. MIT License.

package automation

import (
	"errors"
	"fmt"
	"runtime"

	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/editor/gibake"
	"kaijuengine.com/rendering/lighting"
)

func (l *lightDraft) forPreview(stage string) lighting.Config {
	c := l.config
	if l.previewGI != nil && stage == l.giStage {
		p := c.Resolve(stage, l.giPlatform)
		p.BakedGI.Enabled = true
		c = c.With(stage, l.giPlatform, p, false).WithGI(stage, l.giPlatform, l.previewGI)
	}
	return c
}

func giReport(c lighting.Config, stage, platform string) Args {
	g := c.GIFor(stage, platform)
	settings := c.Resolve(stage, platform).BakedGI.Defaults(platform)
	out := Args{"available": g != nil, "stage": stage, "platform": platform, "settings": settings}
	out["quality"] = settings.Quality()
	out["qualities"] = lighting.ProbeQualities()
	if g != nil {
		out["preview"], out["probes"], out["regions"], out["bytes"] = g.Preview, g.Probes, g.Regions, g.Bytes
		out["residentBytes"] = lighting.ProbeResidentBytes(g.Regions, g.Probes)
		out["backend"], out["adapter"], out["fallback"], out["warnings"] = g.Backend, g.Adapter, g.Fallback, g.Warnings
		out["fingerprint"], out["digest"] = g.Fingerprint, g.Digest
	}
	return out
}

func giSlice[T any](a []T, start, limit int) []T {
	start = min(start, len(a))
	return a[start:min(start+limit, len(a))]
}

func (b *batch) inspectGI(a Args) (any, error) {
	q := struct {
		Platform, Entity string
		Layout           bool
		Offset, Limit    int
	}{Platform: runtime.GOOS, Limit: 50}
	if err := renderdiag.Decode(a, &q); err != nil {
		return nil, err
	}
	if !lighting.ValidPlatform(q.Platform) || q.Offset < 0 || q.Limit < 1 || q.Limit > 200 {
		return nil, errors.New("expected valid platform, offset >= 0 and limit 1..200")
	}
	stage := b.doc.Stage.Id
	c := b.light.forPreview(stage)
	out := giReport(c, stage, q.Platform)
	if q.Entity != "" {
		sample, err := b.doc.InspectGIInstance(b.ctx, q.Entity)
		if err != nil {
			return nil, err
		}
		out["instance"] = sample
	}
	if g := c.GIFor(stage, q.Platform); g != nil {
		err := b.doc.CheckGI(b.ctx, c, q.Platform)
		if err == nil {
			_, err = g.ReadField(b.doc.Files)
		}
		out["current"] = err == nil
		if err != nil {
			out["reason"] = err.Error()
		}
	}
	if b.live {
		stats, err := b.a.Invoke(b.ctx, "render.gi_stats", nil)
		if err != nil {
			return nil, err
		}
		out["runtime"] = stats
	}
	classes, err := b.doc.GIClassifications(b.ctx)
	if err != nil {
		return nil, err
	}
	out["entities"] = len(classes)
	rows := []Args{}
	for _, r := range giSlice(classes, q.Offset, q.Limit) {
		rows = append(rows, Args{"id": r.ID, "name": r.Name, "mode": r.Mode, "reason": r.Reason})
	}
	out["classifications"] = rows
	total := len(classes)
	if q.Layout {
		scene, err := b.doc.GIScene(b.ctx, c, q.Platform, true)
		if err != nil {
			return nil, err
		}
		layout, err := gibake.Layout(b.ctx, scene, c.Resolve(stage, q.Platform).BakedGI.Defaults(q.Platform))
		if err != nil {
			return nil, err
		}
		out["layout"] = Args{
			"grids": layout.Regions, "issues": giSlice(layout.Issues, q.Offset, q.Limit), "issueCount": len(layout.Issues),
			"regions": layout.RegionCount, "bytes": layout.MemoryBytes, "archiveBytes": layout.ArchiveBytes,
			"spacing": layout.Spacing, "probes": len(layout.Positions),
			"positions": giSlice(layout.Positions, q.Offset, q.Limit), "warnings": append(scene.Warnings, layout.Warnings...),
		}
		total = max(total, len(layout.Positions), len(layout.Issues))
	}
	if q.Offset < total-q.Limit {
		out["nextOffset"] = q.Offset + q.Limit
	}
	return out, nil
}

func (b *batch) giCall(name string, a Args) (any, error) {
	if name == "render.gi_inspect" {
		return b.inspectGI(a)
	}
	jobs := b.doc.GIJobs
	if jobs == nil {
		jobs = &b.giJobs
	}
	draft := b.light
	id := b.doc.Stage.Id
	if name != "render.gi_status" {
		if err := b.independent(); err != nil {
			return nil, err
		}
	}
	var next lighting.Config
	var platform string
	var err error
	if name == "render.gi_bake" {
		var q struct {
			Platform               string
			Remove, Preview, Async bool
		}
		if err := renderdiag.Decode(a, &q); err != nil {
			return nil, err
		}
		platform = q.Platform
		if id == "" || !lighting.ValidPlatform(platform) {
			return nil, errors.New("GI baking needs a saved Stage and valid platform")
		}
		if q.Remove {
			if q.Preview || q.Async {
				return nil, errors.New("cannot combine remove with async or preview")
			}
			p := draft.config.Resolve(id, platform)
			p.BakedGI.Enabled = false
			draft.config = draft.config.WithGI(id, platform, nil).With(id, platform, p, false)
			draft.changed, draft.previewGI = true, nil
			return giReport(draft.config, id, platform), nil
		}
		if q.Async {
			j, err := jobs.Start(b.doc, draft.config, platform, q.Preview)
			if err != nil {
				return nil, err
			}
			return Args{"jobId": j.ID, "state": "running", "preview": j.Preview, "stage": id, "platform": platform}, nil
		}
		next, err = b.doc.BakeGI(b.ctx, draft.config, platform, q.Preview, nil)
		if err == nil {
			err = b.doc.CheckGI(b.ctx, next, platform)
		}
	} else {
		var q struct{ JobID string }
		if err := renderdiag.Decode(a, &q); err != nil {
			return nil, err
		}
		j := jobs.Current()
		if name == "render.gi_status" && q.JobID == "" && j == nil {
			return Args{"state": "idle"}, nil
		}
		if j == nil || q.JobID != j.ID && (q.JobID != "" || name != "render.gi_status") {
			return nil, errors.New("unknown GI job, inspect render.gi_status")
		}
		if name == "render.gi_cancel" {
			j.Cancel()
		}
		if name != "render.gi_apply" {
			state, done, total, e := j.Status()
			out := Args{"jobId": j.ID, "stage": j.Stage, "platform": j.Platform, "preview": j.Preview, "state": state, "done": done, "total": total}
			if e != nil {
				out["reason"] = e.Error()
			}
			return out, nil
		}
		platform = j.Platform
		next, err = j.Apply(b.ctx, b.doc, draft.config)
	}
	if err != nil {
		return nil, fmt.Errorf("baked GI: %w", err)
	}
	g := next.GIFor(id, platform)
	if g == nil {
		return nil, errors.New("GI job returned no product")
	}
	draft.changed = true
	draft.previewGI = nil
	if g.Preview {
		draft.previewGI, draft.giStage, draft.giPlatform = g, id, platform
	} else {
		draft.config = next
	}
	return giReport(next, id, platform), nil
}
