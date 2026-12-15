// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/ui"
)

func (q *qualityState) samplePicker(r controls) {
	if q.samples == 0 {
		q.samples = 30
	}
	r.choose("GPU frames", []string{"30", "60", "120", "240"}, strconv.Itoa(q.samples), func(v string) {
		q.samples, _ = strconv.Atoi(v)
	})
}

func (w *Workspace) gpuPanel(r controls) {
	x, q := &w.exploration, &w.quality
	r.hint("Replays a frozen view, including lighting and compositing. Passes overlap.")
	q.samplePicker(r)
	layers := w.previewSource().ProfileLayers()
	if len(layers) == 0 {
		q.bypass = ""
	} else {
		row := r.add("select")
		row.Children[0].InnerLabel().SetText("Bypass layer")
		picker := row.Children[1].UI.ToSelect()
		picker.ClearOptions()
		picker.AddOption("None", "")
		selected := 0
		for i, l := range layers {
			picker.AddOption(fmt.Sprintf("%d · %s", i+1, cmp.Or(l.Name, l.ID)), l.ID)
			if l.ID == q.bypass {
				selected = i + 1
			}
		}
		picker.PickOptionWithoutEvent(selected)
		q.bypass = picker.Value()
		row.Children[1].UI.AddEvent(ui.EventTypeChange, func() { q.bypass = picker.Value(); w.refresh() })
	}
	label := "Measure GPU time"
	if q.bypass != "" {
		label = "Measure with and without layer"
	}
	r.button(label, func() {
		job := automation.StudioJob{Frames: q.samples, WithoutLayer: q.bypass}
		w.status("Measuring GPU time…")
		w.refresh()
		w.runDiagnostic(job, func(result automation.StudioResult, err error) {
			w.refresh()
			if err != nil {
				w.report(err)
				return
			}
			x.profile = &result.Profile
			w.status("Profile ready")
		})
	})
	if p := x.profile; p != nil {
		r.heading("Last frozen frame")
		r.hint(p.Device)
		r.hint(fmt.Sprintf("%s · %d × %d · %.3f s", p.Mesh, p.Width, p.Height, p.Time))
		if p.StagePose {
			r.hint("Selected Stage pose")
		} else if p.Clip != "" {
			r.hint(fmt.Sprintf("%s · pose %.3f s", p.Clip, p.PoseTime))
		}
		if p.Shadows {
			r.hint("Directional shadows enabled")
		}
		if !p.Supported {
			r.hint(p.Reason)
			return
		}
		r.hint(fmt.Sprintf("%d / %d complete · %d warmup · %d skipped · %d dropped passes", p.Frames, p.Requested, p.Warmup, p.Skipped, p.DroppedPasses))
		r.heading(fmt.Sprintf("Median %.3f ms · p95 %.3f ms", p.MedianMS, p.P95MS))
		r.hint(fmt.Sprintf("Median absolute deviation %.4f ms", p.MADMS))
		if c := p.Comparison; c != nil {
			name := c.WithoutLayer
			for _, l := range layers {
				if l.ID == name {
					name = cmp.Or(l.Name, name)
					break
				}
			}
			r.hint("Without " + name)
			if c.Bypassed.Supported {
				r.hint(fmt.Sprintf("%d frames · %.3f / %.3f ms", c.Bypassed.Frames, c.Bypassed.MedianMS, c.Bypassed.P95MS))
				showFrameChange(r, c.Change)
			} else {
				r.hint(c.Bypassed.Reason)
			}
		}
		r.heading("Pass · median / p95")
		for _, name := range sortedPasses(p.Passes) {
			t := p.Passes[name]
			r.hint(fmt.Sprintf("%s · %.4f / %.4f ms · n=%d", name, t.MedianMS, t.P95MS, t.Samples))
		}
	}
}

func sortedPasses(passes map[string]ms.PassTimings) []string {
	return slices.SortedFunc(maps.Keys(passes), func(a, b string) int {
		return cmp.Or(cmp.Compare(passes[b].MedianMS, passes[a].MedianMS), cmp.Compare(a, b))
	})
}

func showFrameChange(r controls, delta *ms.FrameChange) {
	if delta == nil {
		r.hint("No comparable GPU measurements.")
		return
	}
	r.hint(fmt.Sprintf("Change from original · median %+.4f ms · p95 %+.4f ms", delta.MedianMS, delta.P95MS))
	if delta.WithinSpread {
		r.hint("Median change is within combined timing spread. Repeat before deciding.")
	}
}
