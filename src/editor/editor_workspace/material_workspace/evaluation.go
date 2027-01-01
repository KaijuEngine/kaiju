// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"context"
	"fmt"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/localization"
)

// Compare an approved candidate and the source under identical independent
// views. Both timings include the same background and composition work.
func (w *Workspace) evaluatePanel(r controls, candidate ms.State) {
	g, q := &w.exploration.gallery, &w.quality
	if g.evaluation == ms.Revision(candidate) {
		w.showSheet(r)
		if g.job != nil {
			return
		}
		if len(g.images) > 0 {
			showFrameChange(r, q.change)
		}
	}
	q.samplePicker(r)
	r.button(r.w.messages().Label("editor.panel.measureVisualAndGPUChanges", "Measure visual and GPU changes"), w.messages().Label("editor.material.help.evaluation.compare", "Render the original and candidate under the same conditions to compare their images and GPU timings."), func() {
		original := w.state.Clone()
		frame, err := w.studyFrame(original, 640, 360)
		if err != nil {
			w.report(err)
			return
		}
		frames := q.samples
		g.cancelSheet()
		ctx, cancel := context.WithCancel(context.Background())
		job := &sheetJob{cancel}
		g.job, g.images, g.evaluation = job, nil, ms.Revision(candidate)
		q.change = nil
		root, host := w.ed.ProjectFileSystem().Root.Name(), w.Host
		w.status(w.messages().Label("editor.panel.measuringTwoIsolated640360Views", "Measuring two isolated 640 × 360 views…"))
		w.refresh()
		go func() {
			var cards []studyImage
			var failure error
			var profiles [2]ms.GPUProfile
			for i, s := range []ms.State{original, candidate} {
				frame.Revision = ms.Revision(s)
				result, err := automation.RunStudioJob(ctx, root, s, automation.StudioJob{Frame: frame, Frames: frames, IncludeImage: true})
				if err != nil {
					failure = err
					break
				}
				profiles[i] = result.Profile
				label := []string{w.messages().Label("editor.material.controls.source", "Source"), w.messages().Label("editor.material.more.candidate", "Candidate")}[i]
				if result.Profile.Supported {
					label += fmt.Sprintf(" · %.3f / %.3f ms", result.Profile.MedianMS, result.Profile.P95MS)
				} else {
					label += " · " + w.messages().Label("editor.material.more.gpu", "GPU timing unavailable")
				}
				cards = append(cards, studyImage{label, result.Image})
			}
			if len(cards) == 2 {
				delta, rms := differenceImage(cards[0].image, cards[1].image)
				cards = append(cards, studyImage{w.messages().FormatLabel("editor.material.more.rgb", "RGB difference · RMS {rms}", localization.Args{"rms": fmt.Sprintf("%.5f", rms)}), delta})
			}
			if ctx.Err() != nil {
				return
			}
			host.RunOnMainThread(func() {
				defer cancel()
				if g.job != job || ctx.Err() != nil {
					return
				}
				g.job = nil
				if failure != nil {
					w.report(failure)
				} else {
					g.images = cards
					q.change = profiles[0].ChangeTo(profiles[1])
					w.status(w.messages().FormatLabel("editor.material.more.frames", "Median / p95 frame time · {original} source and {candidate} candidate frames", localization.Args{"original": profiles[0].Frames, "candidate": profiles[1].Frames}))
				}
				w.refresh()
			})
		}()
	})
}
