package vfx_workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/vfx"
)

const galleryLimit = 8

type galleryEntry struct {
	name, category, description string
	data                        []byte
	at                          float64
}

type galleryState struct {
	variants                          []galleryEntry
	list                              []galleryEntry
	open, variations, draft, expanded bool
	selected                          int
	yaw                               matrix.Float
	times                             []float64
	worst                             float64
	thumbs, analysis                  galleryJob
	duration                          float64
	span                              matrix.Float
	center                            matrix.Vec3
	fit, overdraw                     bool
}

type galleryJob struct {
	cancel context.CancelFunc
	out    chan galleryResult
}

type galleryResult struct {
	index int
	sheet automation.GallerySheet
	err   error
}

// Workers get immutable source bytes and a snapshot of the replay inputs.
// Replacing a job drops its channel, so stale pixels cannot reach new cards.
func (j *galleryJob) stop() {
	if j.cancel != nil {
		j.cancel()
		*j = galleryJob{}
	}
}

func (j *galleryJob) start(entries []galleryEntry, base []byte, times []float64, yaw matrix.Float, studio string, playback automation.GalleryPlayback) {
	j.stop()
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan galleryResult, 1)
	*j = galleryJob{cancel, out}
	items := slices.Clone(entries)
	go func() {
		defer close(out)
		for i, e := range items {
			if ctx.Err() != nil {
				return
			}
			samples := times
			if samples == nil {
				samples = []float64{e.at}
			}
			sheet, err := playback.RenderSheet(ctx, e.data, base, samples, yaw, studio)
			select {
			case out <- galleryResult{i, sheet, err}:
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (w *Workspace) galleryFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"openGallery":     func(*document.Element) { w.openGallery() },
		"galleryClose":    func(*document.Element) { w.closeGallery() },
		"galleryPresets":  func(*document.Element) { w.galleryList(false, 0) },
		"galleryVariants": func(*document.Element) { w.galleryList(true, 0) },
		"galleryPick":     func(e *document.Element) { w.galleryPick(w.element("galleryCards").IndexOfChild(e) - 1) },
		"galleryStore": func(*document.Element) {
			field := w.element("galleryName").UI.ToInput()
			profile := w.element("galleryProfile").UI.ToSelect()
			data, category := w.model.Data(), "Artist"
			if platform := profile.Value(); platform != "" {
				baked, err := vfx.BakePlatform(data, platform)
				if err != nil {
					w.galleryStatus(err.Error())
					return
				}
				data, category = baked, profile.Name()
			}
			if err := w.pinVariation(field.Text(), data, category); err != nil {
				w.galleryStatus(err.Error())
				return
			}
			field.SetTextWithoutEvent("")
			profile.PickOptionWithoutEvent(0)
			w.galleryList(true, len(w.gallery.variants)-1)
		},
		"galleryDiscard": func(*document.Element) {
			g := &w.gallery
			if !g.variations || g.selected < 0 {
				return
			}
			g.variants = slices.Delete(g.variants, g.selected, g.selected+1)
			w.galleryList(true, min(g.selected, len(g.variants)-1))
		},
		"galleryCompare": func(*document.Element) {
			if w.capture != nil {
				w.galleryPreview(!w.gallery.draft, w.capture.player.seconds())
			}
		},
		"galleryUse": func(*document.Element) { w.galleryUse() },
		"galleryFit": func(*document.Element) {
			if w.gallery.span > 0 {
				w.gallery.fit = !w.gallery.fit
				w.galleryView()
			}
		},
		"galleryOverdraw": func(*document.Element) {
			if w.capture != nil {
				w.gallery.overdraw = !w.gallery.overdraw
				w.galleryPreview(w.gallery.draft, w.capture.player.seconds())
			}
		},
		"galleryAngle": func(e *document.Element) {
			switch e.Attribute("id") {
			case "galleryFront":
				w.gallery.yaw = 0
			case "gallerySide":
				w.gallery.yaw = 90
			case "galleryBack":
				w.gallery.yaw = 180
			}
			w.galleryView()
			w.galleryAnalyze()
		},
		"galleryLighting": func(*document.Element) { w.galleryView(); w.galleryAnalyze() },
		"galleryPlay": func(*document.Element) {
			if w.capture != nil {
				w.capture.player.paused = !w.capture.player.paused
			}
		},
		"galleryScrub": func(e *document.Element) {
			if w.capture != nil {
				p := &w.capture.player
				p.seek(float64(e.UI.ToSlider().Value()) * p.duration)
			}
		},
		"gallerySample": func(e *document.Element) {
			if pt, ok := e.UI.CursorPositionInBox(); ok && len(w.gallery.times) > 0 && w.capture != nil {
				n := len(w.gallery.times)
				w.capture.player.seek(w.gallery.times[min(n-1, max(0, int(pt.X()*matrix.Float(n))))])
			}
		},
		"galleryWorst": func(*document.Element) {
			if w.capture != nil && w.gallery.analysis.out == nil && len(w.gallery.times) > 0 {
				w.capture.player.seek(w.gallery.worst)
			}
		},
	}
}

func (w *Workspace) initGallery() {
	if _, ok := w.Doc.GetElementById("galleryTools"); !ok {
		return
	}
	w.galleryPanels(false)
	w.element("galleryName").UI.ToInput().SetSubmitOnBlur(false)
}

func (w *Workspace) galleryPanels(open bool) {
	for _, id := range []string{"galleryTools", "galleryReview", "galleryShelf", "galleryStrip"} {
		w.element(id).UI.SetVisibility(open)
	}
	for _, id := range []string{"vfxTools", "vfxSide", "vfxRight", "vfxTracks"} {
		w.element(id).UI.SetVisibility(!open)
	}
}

// ShareVariation copies an explicitly shared automation snapshot. A private
// MCP session is never enumerated or mutated by the artist's gallery.
func (w *Workspace) ShareVariation(name string, data []byte) error {
	if w.gallery.open {
		return errors.New("finish reviewing the VFX gallery before sharing another variation")
	}
	if err := w.pinVariation(name, data, "Agent"); err != nil {
		return err
	}
	w.element("openGallery").InnerLabel().SetText(fmt.Sprintf("%s (%d)", w.Host.Messages.Label("editor.vfx.gallery", "Gallery"), len(w.gallery.variants)))
	w.message(w.Host.Messages.Label("editor.vfx.variationReadyInGallery", "Variation ready in Gallery") + " · " + name)
	return nil
}

func (w *Workspace) pinVariation(name string, data []byte, category string) error {
	name = strings.TrimSpace(name)
	if len(name) == 0 || len(name) > 128 {
		return errors.New("enter a name of 1 to 128 bytes")
	}
	g := &w.gallery
	if len(g.variants) >= galleryLimit {
		return errors.New("gallery full, discard a variation first")
	}
	for _, v := range g.variants {
		if v.name == name {
			return errors.New("choose a unique variation name")
		}
	}
	e, err := vfx.Decode(data)
	if err != nil {
		return err
	}
	at := w.player.seconds()
	if at <= 0 || at > previewDuration(&e) {
		at = min(1.0, previewDuration(&e)*.45)
	}
	g.variants = append(g.variants, galleryEntry{name, category, e.Name, bytes.Clone(data), min(at, 120)})
	return nil
}

func (w *Workspace) openGallery() {
	if w.model == nil || w.capture != nil || w.gallery.open {
		return
	}
	w.endComparison()
	g := &w.gallery
	g.open = true
	g.overdraw = w.player.budget.Overdraw
	g.expanded = w.element("vfxView").HasClass("expanded")
	if g.expanded {
		w.Doc.SetElementClasses(w.element("vfxView"), "preview")
	}
	w.galleryPanels(true)
	w.galleryList(len(g.variants) > 0, 0)
}

func (w *Workspace) closeGallery() {
	g := &w.gallery
	if !g.open {
		return
	}
	g.thumbs.stop()
	g.analysis.stop()
	w.capture.Close()
	w.galleryPanels(false)
	if g.expanded {
		w.Doc.SetElementClasses(w.element("vfxView"), "preview", "expanded")
	}
	*g = galleryState{variants: g.variants}
	label := w.Host.Messages.Label("editor.vfx.gallery", "Gallery")
	if len(g.variants) > 0 {
		label = fmt.Sprintf("%s (%d)", w.Host.Messages.Label("editor.vfx.gallery", "Gallery"), len(g.variants))
	}
	w.element("openGallery").InnerLabel().SetText(label)
	w.poll = 0
	w.refreshPending = true
}

func (w *Workspace) galleryStatus(text string) {
	e := w.element("galleryMessage")
	e.InnerLabel().SetText(text)
	e.SetAttribute("title", text)
}

func (w *Workspace) galleryList(variations bool, index int) {
	g := &w.gallery
	w.capture.Close()
	g.analysis.stop()
	g.thumbs.stop()
	g.variations, g.draft, g.selected = variations, false, -1
	g.list = nil
	if variations {
		g.list = slices.Clone(g.variants)
	} else {
		for _, p := range vfx.Library() {
			data, err := vfx.PresetSource(p.ID)
			if err != nil {
				w.galleryStatus(err.Error())
				continue
			}
			g.list = append(g.list, galleryEntry{p.Name, p.Category, p.Description, data, p.PreviewTime})
		}
	}
	w.element("galleryPresets").UI.SetDisabled(!variations)
	w.element("galleryVariants").UI.SetDisabled(variations)
	w.highlight(w.element("galleryPresets"), "grow", "active", !variations)
	w.highlight(w.element("galleryVariants"), "grow", "active", variations)
	if w.Host.Messages != nil {
		w.element("galleryCount").InnerLabel().SetText(w.Host.Messages.Format("editor.vfx.gallery.count", localization.Args{"effects": len(g.list), "pinned": len(g.variants), "limit": galleryLimit}))
	} else {
		w.element("galleryCount").InnerLabel().SetText(fmt.Sprintf("%d effects · %d/%d pinned", len(g.list), len(g.variants), galleryLimit))
	}
	w.element("galleryDiscard").UI.SetDisabled(!variations || len(g.list) == 0)
	w.element("galleryUse").UI.SetDisabled(len(g.list) == 0)
	w.element("galleryCompare").UI.SetDisabled(len(g.list) == 0 || !variations)
	w.element("galleryCompare").UI.SetVisibility(variations && len(g.list) > 0)
	w.element("galleryDiscard").UI.SetVisibility(variations && len(g.list) > 0)
	use := w.Host.Messages.Label("editor.vfx.openPreset", "Open preset")
	if variations {
		use = w.Host.Messages.Label("editor.vfx.applyVariation", "Apply variation")
	}
	w.element("galleryUse").InnerLabel().SetText(use)
	cards := w.element("galleryCards")
	for i, row := range w.rows(cards, len(g.list)) {
		e := &g.list[i]
		row.SetAttribute("title", w.Host.Messages.Label("editor.vfx.preview", "Preview")+" "+e.name+". "+e.description)
		row.Children[0].UIPanel.SetColor(matrix.ColorBlack())
		row.Children[1].Children[0].InnerLabel().SetText(e.name)
		row.Children[1].Children[1].InnerLabel().SetText(fmt.Sprintf("%s   %.2f s", e.category, e.at))
	}
	w.Doc.ApplyStyles()
	cards.UIPanel.ResetScroll()
	if len(g.list) == 0 {
		w.element("galleryTitle").InnerLabel().SetText(w.Host.Messages.Label("editor.vfx.noPinnedVariations", "No pinned variations"))
		w.element("gallerySummary").InnerLabel().SetText(w.Host.Messages.Label("editor.vfx.pinYourDraftOrAskAn", "Pin your draft or ask an agent to share a variation."))
		w.galleryStatus(w.Host.Messages.Label("editor.vfx.gallery.pinHelp", "Pin draft keeps a temporary copy in this workspace. Save an effect to keep it on disk."))
		w.galleryNoPreview()
		return
	}
	g.thumbs.start(g.list, nil, nil, 0, "night", w.capturePlayback())
	w.galleryPick(index)
}

func (w *Workspace) galleryNoPreview() {
	w.gallery.analysis.stop()
	w.galleryClearStats()
	for _, id := range []string{"galleryCapacity", "galleryLive", "galleryTime"} {
		w.element(id).InnerLabel().SetText("")
	}
	w.element("galleryScrub").UI.ToSlider().SetValueWithoutEvent(0)
	w.element("galleryPlay").InnerLabel().SetText(w.Host.Messages.Label("editor.vfx.play", "Play"))
	w.element("galleryUse").UI.SetDisabled(true)
}

func (w *Workspace) galleryPick(i int) {
	g := &w.gallery
	if i < 0 || i >= len(g.list) {
		return
	}
	g.selected = i
	g.span = 0
	g.fit = true
	entry := &g.list[i]
	cards := w.element("galleryCards")
	for k, row := range cards.Children[1:] {
		w.highlight(row, "galleryCard", "selected", k == i)
	}
	w.Doc.ApplySubtreeStyles(cards)
	cards.UIPanel.ScrollToChild(cards.Children[i+1].UI)
	at := entry.at
	if g.variations {
		at = w.player.seconds()
	}
	w.galleryPreview(false, at)
	w.galleryAnalyze()
}

func (w *Workspace) galleryPreview(draft bool, seconds float64) {
	g := &w.gallery
	entry := g.list[g.selected]
	data, title := entry.data, entry.name
	if draft {
		data, title = w.model.Data(), w.Host.Messages.Label("editor.vfx.workingDraft", "Working draft")+" · "+w.model.Effect().Name
	}
	e, p, err := vfx.DecodePlan(data)
	var next *effects.Playback
	budget := w.player.budget
	budget.Overdraw = g.overdraw
	if err == nil {
		next, err = effects.NewBudgeted(w.Host, p, budget)
	}
	if err != nil {
		w.capture.Close()
		w.galleryNoPreview()
		w.element("galleryTitle").InnerLabel().SetText(w.Host.Messages.Label("editor.vfx.previewUnavailable", "Preview unavailable"))
		w.element("gallerySummary").InnerLabel().SetText(entry.description)
		w.galleryStatus(err.Error())
		return
	}
	w.capture.Close()
	g.draft = draft
	if !draft {
		g.duration = previewDuration(&e)
		if g.variations {
			g.duration = max(g.duration, w.player.duration)
		}
	}
	c := w.beginCapture(next, p, g.duration, nil)
	c.player.budget = budget
	c.player.seek(seconds)
	w.galleryView()
	w.element("galleryTitle").InnerLabel().SetText(title)
	label := w.Host.Messages.Label("editor.vfx.showDraft", "Show draft")
	if draft {
		label = w.Host.Messages.Label("editor.vfx.showVariation", "Show variation")
	}
	w.element("galleryCompare").InnerLabel().SetText(label)
	unchanged := g.variations && bytes.Equal(entry.data, w.model.Data())
	w.element("galleryUse").UI.SetDisabled(draft || unchanged)
	if g.variations {
		label := w.Host.Messages.Label("editor.vfx.applyVariation", "Apply variation")
		if unchanged {
			label = w.Host.Messages.Label("editor.vfx.currentDraft", "Current draft")
		}
		w.element("galleryUse").InnerLabel().SetText(label)
	}
	overdraw := w.Host.Messages.Label("editor.vfx.overdraw", "Overdraw")
	if g.overdraw {
		overdraw = w.Host.Messages.Label("editor.vfx.fullColor", "Full color")
	}
	w.element("galleryOverdraw").InnerLabel().SetText(overdraw)
	w.element("gallerySummary").InnerLabel().SetText(entry.description)
	if w.Host.Messages != nil {
		w.element("galleryCapacity").InnerLabel().SetText(w.Host.Messages.Format("editor.vfx.gallery.capacity", localization.Args{"layers": p.Layers(), "slots": p.RenderCapacity()}))
	} else {
		w.element("galleryCapacity").InnerLabel().SetText(fmt.Sprintf("%d layers · %d slots", p.Layers(), p.RenderCapacity()))
	}
}

func (w *Workspace) galleryView() {
	c := w.capture
	if c == nil {
		return
	}
	if c.restore != nil {
		c.restore()
		c.restore = nil
	}
	pitch := matrix.Float(-18)
	g := &w.gallery
	var center *matrix.Vec3
	var span *matrix.Float
	label := w.Host.Messages.Label("editor.vfx.fitView", "Fit view")
	if g.fit && g.span > 0 {
		target := g.center.Add(w.origin)
		center, span = &target, &g.span
		label = w.Host.Messages.Label("editor.vfx.resetView", "Reset view")
	}
	w.element("galleryFit").InnerLabel().SetText(label)
	if err := c.SetView(&g.yaw, &pitch, span, center, w.element("galleryStudio").UI.ToSelect().Value(), nil, 1); err != nil {
		w.galleryStatus(err.Error())
	}
}

func (w *Workspace) galleryUse() {
	g := &w.gallery
	if g.selected < 0 || w.capture == nil || g.draft {
		return
	}
	item := g.list[g.selected]
	if !g.variations {
		w.closeGallery()
		w.confirmReplace(func() { w.openSource("", item.data, true) })
		return
	}
	if bytes.Equal(item.data, w.model.Data()) {
		return
	}
	// Keep the current asset identity and disk baseline. The new revision
	// must pass the same lock and renderer checks as an automation edit.
	next, err := w.model.WithSource(item.data)
	if err == nil {
		err = w.player.replace(w.Host, next.Plan(), false)
	}
	if err != nil {
		g.analysis.stop()
		w.galleryStatus(err.Error())
		return
	}
	w.model = next
	w.closeGallery()
	w.changed()
	w.frameEffect()
	if w.Host.Messages != nil {
		w.message(w.Host.Messages.Format("editor.vfx.gallery.applied", localization.Args{"name": item.name}))
	} else {
		w.message("Applied " + item.name + " · Undo to restore your draft")
	}
}

func (w *Workspace) galleryClearStats() {
	w.gallery.times = nil
	for _, id := range []string{"galleryChange", "galleryFlicker", "galleryDelta", "galleryMotion", "galleryRange"} {
		w.element(id).InnerLabel().SetText("")
	}
	w.element("galleryWorst").UI.SetDisabled(true)
	w.element("galleryFit").UI.SetDisabled(true)
	w.element("galleryImages").UIPanel.SetColor(matrix.ColorBlack())
}

func (w *Workspace) galleryAnalyze() {
	g := &w.gallery
	g.analysis.stop()
	w.galleryClearStats()
	if g.selected < 0 || w.capture == nil {
		return
	}
	item := g.list[g.selected]
	var base []byte
	if g.variations {
		base = w.model.Data()
	}
	const frames = 6
	g.times = make([]float64, frames)
	end := min(120.0, g.duration)
	for i := range g.times {
		g.times[i] = matrix.Round(end*float64(i)/frames/vfx.Tick) * vfx.Tick
	}
	w.galleryStatus(w.Host.Messages.Label("editor.vfx.gallery.sampling", "Sampling candidate motion…"))
	g.analysis.start([]galleryEntry{item}, base, g.times, g.yaw, w.element("galleryStudio").UI.ToSelect().Value(), w.capturePlayback())
}

// Reuse one texture per card position, plus the strip. Keeping the bindings
// alive also lets in-flight Vulkan frames finish sampling the previous image.
func (w *Workspace) galleryImage(e *document.Element, img *image.RGBA, slot int) {
	key := "__editor/vfx/gallery/" + strconv.Itoa(slot)
	cache := w.Host.TextureCache()
	tex, ok := cache.Find(key, textures.TextureFilterLinear)
	if ok {
		tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{
			Region: matrix.Vec4i{0, 0, int32(img.Rect.Dx()), int32(img.Rect.Dy())}, Pixels: img.Pix,
		}})
	} else {
		var err error
		tex, err = cache.InsertRawTexture(key, img.Pix, img.Rect.Dx(), img.Rect.Dy(), textures.TextureFilterLinear)
		if err != nil {
			w.galleryStatus(err.Error())
			return
		}
	}
	if e.UIPanel.Background() != tex {
		e.UIPanel.SetBackground(tex)
	}
	e.UIPanel.SetColor(matrix.ColorWhite())
}

func (w *Workspace) galleryReport(r galleryResult) {
	if r.err != nil {
		w.gallery.times = nil
		w.galleryStatus(r.err.Error())
		return
	}
	g := &w.gallery
	w.galleryImage(w.element("galleryImages"), r.sheet.Image, -1)
	report := r.sheet.Report
	g.worst = report.WorstTime
	g.center, g.span = r.sheet.Center, r.sheet.Span
	// Use the same sampled bounds for both sides of a comparison. The
	// working document may be framed around a completely different origin.
	if g.fit && g.span > 0 {
		w.galleryView()
	}
	w.element("galleryFit").UI.SetDisabled(g.span <= 0)
	w.element("galleryWorst").UI.SetDisabled(false)
	w.element("galleryChange").InnerLabel().SetText(fmt.Sprintf("%s    %.2f%%", w.Host.Messages.Label("editor.vfx.meanChange", "Mean change"), 100*report.MeanChange))
	w.element("galleryFlicker").InnerLabel().SetText(fmt.Sprintf("%s    %.2f%%", w.Host.Messages.Label("editor.vfx.peakFlicker", "Peak flicker"), 100*report.MaxFlicker))
	if g.variations {
		w.element("galleryDelta").InnerLabel().SetText(fmt.Sprintf("%s    %.2f%%", w.Host.Messages.Label("editor.vfx.imageDifference", "Image difference"), 100*r.sheet.Comparison.MaxError))
		w.element("galleryMotion").InnerLabel().SetText(fmt.Sprintf("%s    %.2f%%", w.Host.Messages.Label("editor.vfx.motionDifference", "Motion difference"), 100*r.sheet.Comparison.MaxMotionError))
	}
	if w.Host.Messages != nil {
		w.element("galleryRange").InnerLabel().SetText(w.Host.Messages.Format("editor.vfx.gallery.sampleRange", localization.Args{"samples": len(g.times), "end": fmt.Sprintf("%.2f", g.times[len(g.times)-1])}))
	} else {
		w.element("galleryRange").InnerLabel().SetText(fmt.Sprintf("Candidate · %d samples from 0 to %.2f s", len(g.times), g.times[len(g.times)-1]))
	}
	w.galleryStatus(w.Host.Messages.Label("editor.vfx.gallery.seekHelp", "Click a sample to seek. Diagnostics use authored defaults without project textures or cinematic shading."))
}

func (w *Workspace) updateGallery(dt float64) bool {
	g := &w.gallery
	if !g.open {
		return false
	}
	select {
	case r, ok := <-g.thumbs.out:
		if !ok {
			g.thumbs.stop()
		} else if r.err == nil {
			w.galleryImage(w.element("galleryCards").Children[r.index+1].Children[0], r.sheet.Image, r.index)
		}
	default:
	}
	select {
	case r, ok := <-g.analysis.out:
		if ok {
			w.galleryReport(r)
		}
		g.analysis.stop()
	default:
	}
	w.syncViewport()
	w.syncFloor()
	if w.capture == nil {
		return true
	}
	p := &w.capture.player
	if !w.IsFocusedOnInput() && w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeySpace) {
		p.paused = !p.paused
	}
	p.update(dt, w.origin)
	play := w.Host.Messages.Label("editor.vfx.play", "Play")
	if !p.paused {
		play = w.Host.Messages.Label("editor.vfx.pause", "Pause")
	}
	w.element("galleryPlay").InnerLabel().SetText(play)
	w.element("galleryScrub").UI.ToSlider().SetValueWithoutEvent(float32(p.seconds() / p.duration))
	w.element("galleryTime").InnerLabel().SetText(fmt.Sprintf("%.2f / %.2f s", p.seconds(), p.duration))
	live, dropped := p.stats(-1)
	if w.Host.Messages != nil {
		w.element("galleryLive").InnerLabel().SetText(w.Host.Messages.Format("editor.vfx.gallery.live", localization.Args{"live": live, "dropped": dropped}))
	} else {
		w.element("galleryLive").InnerLabel().SetText(strconv.Itoa(live) + " live · " + strconv.FormatUint(dropped, 10) + " dropped")
	}
	return true
}
