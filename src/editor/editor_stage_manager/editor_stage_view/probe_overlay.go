// Copyright (c) 2015-present Brent Farris. MIT License.
package editor_stage_view

import (
	"context"
	"errors"
	"fmt"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/gibake"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Cap editor geometry independently of the bake budget. Even across large
// layouts each grid gets a proportional share of the displayed samples.
const maxProbeMarkers = 8192

type ProbeDisplay struct {
	Enabled  bool   `json:"enabled"`
	Platform string `json:"platform"`
	Total    int    `json:"total"`
	Shown    int    `json:"shown"`
	Focus    string `json:"focus,omitempty"`
}
type probeOverlay struct {
	ProbeDisplay
	stage    string
	revision uint64
	spacing  matrix.Float
	memory   int
	drawings []rendering.DrawInstance
	keys     []string
}

func (v *StageView) ProbeDisplay() ProbeDisplay { return v.probeOverlay.ProbeDisplay }

func (v *StageView) HideProbeLayout() {
	o := &v.probeOverlay
	for i, d := range o.drawings {
		d.Destroy()
		v.host.MeshCache().RemoveMesh(o.keys[i])
	}
	*o = probeOverlay{}
}

func (v *StageView) updateProbeLayout() {
	o := &v.probeOverlay
	if !o.Enabled {
		return
	}
	g := v.host.LightingProfiles.Resolve(o.stage, o.Platform).BakedGI.Defaults(o.Platform)
	if v.manager.StageId() != o.stage || v.giProject.History().Revision() != o.revision || g.Spacing != o.spacing || g.MemoryMiB != o.memory || !v.EffectiveViewportDisplay().Helpers {
		v.HideProbeLayout()
	}
}

// PlanGI always uses the live Stage snapshot, including unsaved volume edits.
func (v *StageView) PlanGI(ctx context.Context, platform string) (*gibake.Plan, error) {
	ed := v.giProject
	d := authoring.Document{Stage: v.manager.Snapshot(), Name: v.manager.StageName(), Cache: ed.Cache(), Files: ed.ProjectFileSystem(), Bindings: ed.Project().EntityData(), ProjectPPU: ed.Project().Settings.PixelsPerUnit}
	if d.Stage.Id == "" {
		return nil, errors.New("save the Stage before inspecting probes")
	}
	cfg := v.host.LightingProfiles
	scene, err := d.GIScene(ctx, cfg, platform, true)
	if err != nil {
		return nil, err
	}
	plan, err := gibake.Layout(ctx, scene, cfg.Resolve(d.Stage.Id, platform).BakedGI.Defaults(platform))
	if err != nil {
		return nil, err
	}
	plan.Warnings = append(scene.Warnings, plan.Warnings...)
	return plan, nil
}

func probeMarkers(p *gibake.Plan) (groups [3][]matrix.Vec3, shown int) {
	n := len(p.Positions)
	if n == 0 {
		return
	}
	limit := min(n, maxProbeMarkers)
	region := 0
	for i := range limit {
		// Pick one sample per interval with a deterministic offset so regular
		// decimation doesn't hide entire rows on power-of-two grids.
		k := int(int64(i) * int64(n) / int64(limit))
		end := int(int64(i+1) * int64(n) / int64(limit))
		k += int(uint64(uint32(i)*2654435769) * uint64(end-k) >> 32)
		for k >= p.Regions[region].Offset+p.Regions[region].Count {
			region++
		}
		r := p.Regions[region]
		group := 0
		if r.Spacing < p.Spacing {
			group = 1
		} else if r.Spacing > p.Spacing {
			group = 2
		}
		point := p.Positions[k]
		for axis := range 3 {
			delta := matrix.Vec3{}
			delta[axis] = r.Spacing * .055
			groups[group] = append(groups[group], point.Subtract(delta), point.Add(delta))
		}
		shown++
	}
	return
}

func (v *StageView) ShowProbeLayout(platform string, p *gibake.Plan, focus string) error {
	if !v.EffectiveViewportDisplay().Helpers {
		return errors.New("enable Helpers in Viewport Display to see probes")
	}
	target, err := p.FocusIssue(focus)
	if err != nil {
		return err
	}
	v.HideProbeLayout()
	o := &v.probeOverlay
	groups, shown := probeMarkers(p)
	o.ProbeDisplay = ProbeDisplay{true, platform, len(p.Positions), shown, focus}
	o.stage, o.revision = v.manager.StageId(), v.giProject.History().Revision()
	g := v.host.LightingProfiles.Resolve(o.stage, platform).BakedGI.Defaults(platform)
	o.spacing, o.memory = g.Spacing, g.MemoryMiB
	colors := [...]matrix.Color{matrix.NewColor(.05, .65, 1, 1), matrix.NewColor(1, .54, .03, 1), matrix.NewColor(.8, .25, 1, 1), matrix.NewColor(1, .04, .01, 1)}
	var box geometry.AABB
	lines := groups[:]
	if target != nil {
		box = geometry.AABB{Center: target.Center, Extent: matrix.Vec3Max(target.Extent, matrix.NewVec3XYZ(p.Spacing*.35))}
		corners := box.Corners()
		var outline []matrix.Vec3
		for i, corner := range corners {
			for _, bit := range []int{1, 2, 4} {
				if i&bit == 0 {
					outline = append(outline, corner, corners[i|bit])
				}
			}
		}
		lines = append(lines, outline)
	}
	for i, points := range lines {
		if len(points) == 0 {
			continue
		}
		key := fmt.Sprintf("editor.gi.layout.%d", i)
		mesh := rendering.NewMeshGrid(v.host.MeshCache(), key, points, matrix.ColorWhite())
		draw, err := data_binding_renderer.AddWireDrawing(v.host, mesh, nil, colors[i])
		if err != nil {
			v.host.MeshCache().RemoveMesh(key)
			v.HideProbeLayout()
			return err
		}
		o.keys = append(o.keys, key)
		o.drawings = append(o.drawings, draw)
	}
	if target != nil {
		v.Camera().Focus(box)
	}
	return nil
}
