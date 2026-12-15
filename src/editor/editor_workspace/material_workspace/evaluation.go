// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"context"
	"fmt"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/automation"
)

// Compare an approved candidate and the source under identical independent
// views. Both timings include the same background and composition work.
func (w *Workspace) evaluatePanel(r controls, candidate ms.State) {
	x := &w.exploration
	g := &x.gallery
	if g.evaluation == ms.Revision(candidate) {
		w.showSheet(r)
	}
	r.button("Measure visual and GPU changes", func() {
		g.cancelSheet()
		ctx, cancel := context.WithCancel(context.Background())
		job := &sheetJob{cancel}
		g.job, g.images, g.evaluation = job, nil, ms.Revision(candidate)
		root, host, exposure := w.ed.ProjectFileSystem().Root.Name(), w.Host, w.preview.exposure
		clock, mesh := x.clock, w.preview.meshID
		if mesh == "selected" {
			mesh = w.preview.shape.Key()
		}
		rig := []string{"studio", "daylight", "night", "studio"}[w.preview.rig]
		original := w.state.Clone()
		w.status("Measuring two isolated 640 × 360 views…")
		w.refresh()
		go func() {
			var cards []studyImage
			var failure error
			for i, s := range []ms.State{original, candidate} {
				frame, err := automation.StudioEvaluationFrame(s, 640, 360, mesh, clock, rig, exposure)
				if err != nil {
					failure = err
					break
				}
				result, err := automation.RunStudioJob(ctx, root, s, automation.StudioJob{Frame: frame, Frames: 30})
				if err != nil {
					failure = err
					break
				}
				label := []string{"Source", "Candidate"}[i]
				if result.Profile.Supported {
					label += fmt.Sprintf(" · %.3f / %.3f ms", result.Profile.MedianMS, result.Profile.P95MS)
				} else {
					label += " · GPU timing unavailable"
				}
				img, err := automation.StudioThumbnail(ctx, root, s, 640, 360, mesh, clock, rig, exposure)
				if err != nil {
					failure = err
					break
				}
				cards = append(cards, studyImage{label, img})
			}
			if len(cards) == 2 {
				delta, rms := differenceImage(cards[0].image, cards[1].image)
				cards = append(cards, studyImage{fmt.Sprintf("RGB difference · RMS %.5f", rms), delta})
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
					w.status("Median / p95 frame time · 30 frames per view · " + rig)
				}
				w.refresh()
			})
		}()
	})
}
