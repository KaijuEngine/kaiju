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
	"kaijuengine.com/localization"
)

func (q *qualityState) samplePicker(r controls) {
	if q.samples == 0 {
		q.samples = 30
	}
	r.choose(r.w.messages().Label("editor.material.controls.gPUFrames", "GPU frames"), r.w.messages().Label("editor.material.help.gpuFrames", "Number of frozen frames to measure per GPU timing run. More samples take longer and make percentiles less sensitive to individual frames."), []string{"30", "60", "120", "240"}, strconv.Itoa(q.samples), func(v string) {
		q.samples, _ = strconv.Atoi(v)
	})
}

func (w *Workspace) gpuPanel(r controls) {
	x, q := &w.exploration, &w.quality
	r.hint(r.w.messages().Label("editor.misc.frame", "Replays a frozen view, including lighting and compositing. Passes overlap."))
	q.samplePicker(r)
	layers := w.previewSource().ProfileLayers()
	if len(layers) == 0 {
		q.bypass = ""
	} else {
		row := r.row("select", r.w.messages().Label("editor.material.help.bypass", "Choose a layer to omit in a second timing run. None measures only the full material. The layer stack stays unchanged."))
		row.Children[0].InnerLabel().SetText(w.fixedCaption("Bypass layer"))
		picker := row.Children[1].UI.ToSelect()
		picker.ClearOptions()
		picker.AddOption(w.fixedCaption("None"), "")
		selected := 0
		for i, l := range layers {
			picker.AddOption(fmt.Sprintf("%d · %s", i+1, cmp.Or(w.libraryName(l.ID, l.Name), l.ID)), l.ID)
			if l.ID == q.bypass {
				selected = i + 1
			}
		}
		picker.PickOptionWithoutEvent(selected)
		q.bypass = picker.Value()
		row.Children[1].UI.AddEvent(ui.EventTypeChange, func() { q.bypass = picker.Value(); w.refresh() })
	}
	label := w.fixedCaption("Measure GPU time")
	if q.bypass != "" {
		label = w.fixedCaption("Measure with and without layer")
	}
	r.button(label, r.w.messages().Label("editor.material.help.time", "Time the frozen preview including lighting and compositing. With a bypass layer selected, repeat the measurement without that layer."), func() {
		job := automation.StudioJob{Frames: q.samples, WithoutLayer: q.bypass}
		w.status(w.messages().Label("editor.material.controls.measuringGPUTime", "Measuring GPU time…"))
		w.refresh()
		w.runDiagnostic(job, func(result automation.StudioResult, err error) {
			w.refresh()
			if err != nil {
				w.report(err)
				return
			}
			x.profile = &result.Profile
			w.status(w.messages().Label("editor.material.controls.profileReady", "Profile ready"))
		})
	})
	if p := x.profile; p != nil {
		r.heading(r.w.messages().Label("editor.material.controls.lastFrozenFrame", "Last frozen frame"))
		r.readout(p.Device, r.w.messages().Label("editor.material.help.device", "Graphics device that produced these results. Compare timings on the same GPU and driver."))
		r.readout(fmt.Sprintf("%s · %d × %d · %.3f s", p.Mesh, p.Width, p.Height, p.Time), r.w.messages().Label("editor.material.help.fixed", "The mesh, viewport dimensions and shader time held fixed for this measurement."))
		if p.StagePose {
			r.hint(r.w.messages().Label("editor.material.controls.selectedStagePose", "Selected Stage pose"))
		} else if p.Clip != "" {
			r.hint(w.messages().FormatLabel("editor.material.more.pose", "{clip} · pose {time} s", localization.Args{"clip": p.Clip, "time": fmt.Sprintf("%.3f", p.PoseTime)}))
		}
		if p.Shadows {
			r.hint(r.w.messages().Label("editor.material.controls.directionalShadowsEnabled", "Directional shadows enabled"))
		}
		if !p.Supported {
			r.hint(w.diagnostic(p.Reason))
			return
		}
		r.readout(w.messages().FormatLabel("editor.material.more.progress", "{frames} / {requested} complete · {warmup} warmup · {skipped} skipped · {dropped} dropped passes", localization.Args{"frames": p.Frames, "requested": p.Requested, "warmup": p.Warmup, "skipped": p.Skipped, "dropped": p.DroppedPasses}), r.w.messages().Label("editor.material.help.samples", "Completed samples count toward the timing statistics. Warmup and skipped frames are excluded. Dropped passes have no usable timing."))
		r.help(r.label("heading", w.messages().FormatLabel("editor.material.more.median", "Median {median} ms · p95 {tail} ms", localization.Args{"median": fmt.Sprintf("%.3f", p.MedianMS), "tail": fmt.Sprintf("%.3f", p.P95MS)})), r.w.messages().Label("editor.material.help.median", "Median is the middle GPU frame duration. The 95th percentile shows how long the slower frames take. Lower is faster."))
		r.readout(w.messages().FormatLabel("editor.material.more.deviation", "Median absolute deviation {time} ms", localization.Args{"time": fmt.Sprintf("%.4f", p.MADMS)}), r.w.messages().Label("editor.material.help.deviation", "Typical distance from the median frame time. Smaller values indicate more consistent measurements."))
		if c := p.Comparison; c != nil {
			name := c.WithoutLayer
			for _, l := range layers {
				if l.ID == name {
					name = cmp.Or(w.libraryName(l.ID, l.Name), name)
					break
				}
			}
			r.hint(r.w.messages().Label("editor.material.controls.without", "Without ") + name)
			if c.Bypassed.Supported {
				r.readout(w.messages().FormatLabel("editor.material.more.bypass", "{count} frames · {median} / {tail} ms", localization.Args{"count": c.Bypassed.Frames, "median": fmt.Sprintf("%.3f", c.Bypassed.MedianMS), "tail": fmt.Sprintf("%.3f", c.Bypassed.P95MS)}), r.w.messages().Label("editor.material.help.bypassTimes", "Measured frame count, median duration and 95th percentile duration with the selected effect layer bypassed."))
				showFrameChange(r, c.Change)
			} else {
				r.hint(w.diagnostic(c.Bypassed.Reason))
			}
		}
		r.heading(r.w.messages().Label("editor.material.controls.passMedianP95", "Pass · median / p95"))
		for _, name := range sortedPasses(p.Passes) {
			t := p.Passes[name]
			r.readout(fmt.Sprintf("%s · %.4f / %.4f ms · n=%d", name, t.MedianMS, t.P95MS, t.Samples), r.w.messages().Label("editor.material.help.pass", "Median and 95th percentile GPU time for this pass and the number of samples. Overlapping passes cannot be added to get frame time."))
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
		r.hint(r.w.messages().Label("editor.material.controls.noComparableGPUMeasurements", "No comparable GPU measurements."))
		return
	}
	r.readout(r.w.messages().FormatLabel("editor.material.more.delta", "Change from original · median {median} ms · p95 {tail} ms", localization.Args{"median": fmt.Sprintf("%+.4f", delta.MedianMS), "tail": fmt.Sprintf("%+.4f", delta.P95MS)}), r.w.messages().Label("editor.material.help.delta", "Difference from the original GPU times. Negative values indicate faster rendering and positive values indicate slower rendering."))
	if delta.WithinSpread {
		r.hint(r.w.messages().Label("editor.misc.timing", "Median change is within combined timing spread. Repeat before deciding."))
	}
}
