package animation_workspace

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"maps"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type sheetResult struct {
	image *image.RGBA
	err   error
	label string
}
type reviewUI struct {
	trace      animationdoc.CueTrace
	tracePage  int
	visible    bool
	result     chan sheetResult
	cancel     context.CancelFunc
	revision   string
	generation uint64
	model      *animationdoc.Document
}

func (w *Workspace) reviewFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"animTab": func(e *document.Element) {
			w.closeReview()
			for _, key := range []string{"pose", "motion", "review"} {
				if w.el(key+"Tab") == e {
					w.Doc.SetElementClasses(e, "grow", "active")
					w.Doc.SetElementClasses(w.el(key+"Page"), "animPage")
				} else {
					w.Doc.SetElementClasses(w.el(key+"Tab"), "grow")
					w.Doc.SetElementClasses(w.el(key+"Page"), "animPage", "animHidden")
				}
			}
			w.el("inspector").UIPanel.SetScrollY(0)
			w.changed()
		},
		"applyRecipe": w.applyRecipe,
		"protectItem": func(e *document.Element) {
			if op, ok := w.protection(e.Attribute("data-kind")); ok {
				w.edit(op)
			}
		},
		"warpMarker":     w.warpMarker,
		"closeReview":    func(*document.Element) { w.closeReview() },
		"keepVariant":    w.variantAction,
		"dropVariant":    w.variantAction,
		"compareVariant": w.variantAction,
		"acceptVariant":  w.variantAction,
		"renderSheet":    w.renderSheet,
	}
}

func (w *Workspace) refreshReview() {
	r := &w.review
	if r.model != w.model || r.generation != w.model.Variants.Generation() {
		picker := w.el("variationPicker").UI.ToSelect()
		picker.ClearOptions()
		names := w.model.Variants.Names()
		for _, name := range names {
			picker.AddOption(name, name)
		}
		if len(names) == 0 {
			picker.AddOption(w.messages().Label("editor.anim.noVariations", "No variations"), "")
		}
		picker.PickOptionWithoutEvent(0)
		r.generation = w.model.Variants.Generation()
	}
	if r.revision != w.model.Revision() || r.model != w.model {
		picker := w.el("cueTrack").UI.ToSelect()
		old := picker.Value()
		picker.ClearOptions()
		for i, t := range w.model.Clip().Tracks {
			picker.AddOption(fmt.Sprintf("%d  %s", i, w.timelineTrackLabel(t)), strconv.Itoa(i))
		}
		if len(w.model.Clip().Tracks) == 0 {
			picker.AddOption(w.messages().Label("editor.anim.noTracks", "No tracks"), "")
		}
		picker.PickOptionWithoutEvent(0)
		if old != "" {
			picker.PickOptionByLabelWithoutEvent(old)
		}
		r.revision = w.model.Revision()
		r.model = w.model
		w.closeReview()
	}
	for _, id := range []string{"protectKey", "protectTrack", "protectMarker"} {
		e := w.el(id)
		op, ok := w.protection(e.Attribute("data-kind"))
		e.UI.SetDisabled(!ok)
		if ok && !op.Protected {
			w.Doc.SetElementClasses(e, "grow", "active")
		} else {
			w.Doc.SetElementClasses(e, "grow")
		}
	}
}

func (w *Workspace) analysisOptions() authoring.AnimationAnalysisOptions {
	opts := authoring.AnimationAnalysisOptions{Point: w.preview.motion.point, Samples: w.analysisSamples()}
	if t := w.currentTarget(); t != nil {
		opts.Target = t.Slot
	}
	return opts
}

func (w *Workspace) variantAction(e *document.Element) {
	v := &w.model.Variants
	name := w.el("variationPicker").UI.ToSelect().Value()
	var err error
	switch e.Attribute("id") {
	case "keepVariant":
		name = w.inputText("variationName")
		err = v.Keep(name, w.model)
		if err == nil {
			w.setInput("variationName", "")
			w.message(w.messages().FormatLabel("editor.animUI.kept", "Kept {name} for this session", localization.Args{"name": name}))
		}
	case "dropVariant":
		err = v.Discard(name)
	default:
		candidate, openErr := v.Open(name)
		if openErr != nil {
			w.fail(openErr)
			return
		}
		if e.Attribute("id") == "compareVariant" {
			report, err := w.stageDocument().CompareAnimations(context.Background(), w.model, candidate, w.links, w.analysisOptions())
			if err != nil {
				w.fail(err)
				return
			}
			channels := []string{}
			for i, t := range candidate.Clip().Tracks {
				channels = append(channels, fmt.Sprintf("%d  %s", i, w.timelineTrackLabel(t)))
			}
			w.reviewDetails(w.messages().FormatLabel("editor.animUI.compare", "Compare with {name}", localization.Args{"name": name}), w.comparisonDetails(report)+"\n\n"+w.messages().Label("editor.animUI.candidateTracks", "Candidate tracks")+"\n"+strings.Join(channels, "\n"))
			return
		}
		tracks, parseErr := trackNumbers(w.inputText("acceptTracks"))
		if parseErr != nil {
			w.fail(parseErr)
			return
		}
		err = w.model.Accept(candidate, tracks)
		if err == nil {
			w.timeline.sel = timelineSelection{}
			w.inspector.cue = -1
			w.playing = false
			w.closeReview()
			w.message(w.messages().FormatLabel("editor.animUI.accepted", "Accepted {name}. Undo restores the previous clip.", localization.Args{"name": name}))
		}
	}
	if err != nil {
		w.fail(err)
		return
	}
	w.changed()
}
func (w *Workspace) closeReview() {
	if len(w.review.trace.Events) > tracePageSize {
		w.Doc.SetElementClasses(w.el("tracePages"), "row", "animHidden")
	}
	w.review.trace = animationdoc.CueTrace{}
	w.review.tracePage = 0
	if w.review.cancel != nil {
		w.review.cancel()
		w.review.cancel = nil
		w.review.result = nil
	}
	if w.review.visible {
		w.Doc.SetElementClasses(w.el("reviewWindow"), "reviewWindow", "animHidden")
	}
	w.review.visible = false
}
func (w *Workspace) reviewDetails(title, details string) {
	w.closeReview()
	w.playing = false
	w.refreshTransport()
	w.review.visible = true
	w.el("reviewTitle").InnerLabel().SetText(title)
	w.el("reviewBody").InnerLabel().SetText(details)
	w.el("reviewWindow").UIPanel.SetScrollY(0)
	w.Doc.SetElementClasses(w.el("reviewImage"), "animHidden")
	w.Doc.SetElementClasses(w.el("reviewWindow"), "reviewWindow")
}

func (w *Workspace) renderSheet(_ *document.Element) {
	if w.owner == "" {
		w.message(w.messages().Label("editor.anim.bindAStageOwnerToRenderA", "Bind a Stage owner to render a sheet"))
		return
	}
	var candidate *animationdoc.Document
	if w.el("pairSheet").UI.ToCheckbox().IsChecked() {
		var err error
		candidate, err = w.model.Variants.Open(w.el("variationPicker").UI.ToSelect().Value())
		if err != nil {
			w.fail(err)
			return
		}
	}
	var times []float64
	duration := w.model.Clip().Duration
	if s := w.inputText("sheetTimes"); s != "" {
		for _, v := range strings.Split(s, ",") {
			t, err := animParse(v)
			if err != nil {
				w.fail(err)
				return
			}
			times = append(times, t)
		}
	} else {
		times = []float64{0, duration / 3, 2 * duration / 3, duration}
	}
	cols := min(4, len(times))
	if candidate != nil {
		cols = len(times)
	}
	if len(times) > 16 || cols > 8 {
		w.message(w.messages().Label("editor.anim.chooseUpTo16FramesOr8", "Choose up to 16 frames or 8 pairs"))
		return
	}
	args := automation.Args{"width": 960, "height": 480, "columns": cols}
	doc, owner, links, iso, m := w.stageDocument(), w.owner, maps.Clone(w.links), w.isolated, w.model.Clone()
	w.reviewDetails(w.messages().Label("editor.animUI.sheet", "Contact sheet"), w.messages().Label("editor.animUI.rendering", "Rendering isolated Vulkan frames…"))
	matched := w.messages().Label("editor.animUI.matched", "Working clip above, variation below at matched phases")
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan sheetResult, 1)
	w.review.cancel, w.review.result = cancel, ch
	go func() {
		result, err := automation.AnimationSheet(ctx, doc, owner, links, iso, m, candidate, times, args)
		labels := make([]string, len(times))
		for i, t := range times {
			labels[i] = strconv.FormatFloat(t, 'g', 4, 64)
		}
		label := strings.Join(labels, "   ·   ") + " s"
		if candidate != nil {
			label += "  ·  " + matched
		}
		frame := sheetResult{label: label, err: err}
		if err == nil {
			img, err := png.Decode(bytes.NewReader(result.PNG))
			frame.err = err
			if err == nil {
				frame.image = image.NewRGBA(img.Bounds())
				draw.Draw(frame.image, img.Bounds(), img, image.Point{}, draw.Src)
			}
		}
		ch <- frame
	}()
}

func (w *Workspace) pollReview() {
	select {
	case r := <-w.review.result:
		w.review.cancel()
		w.review.result, w.review.cancel = nil, nil
		if r.err != nil {
			w.reviewDetails(w.messages().Label("editor.animUI.sheet", "Contact sheet"), w.errorText(r.err))
			return
		}
		cache := w.Host.TextureCache()
		const key = "__editor/animation/review"
		tex, ok := cache.Find(key, textures.TextureFilterLinear)
		if !ok {
			var err error
			tex, err = cache.InsertRawTexture(key, r.image.Pix, 960, 480, textures.TextureFilterLinear)
			if err != nil {
				w.fail(err)
				return
			}
		} else {
			tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, 960, 480}, Pixels: r.image.Pix}})
		}
		w.el("reviewImage").UI.ToImage().SetTexture(tex)
		w.Doc.SetElementClasses(w.el("reviewImage"))
		w.el("reviewBody").InnerLabel().SetText(r.label)
	default:
	}
}
