package vfx_workspace

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

// PreviewOptions uses pointers to distinguish an omitted control (preserve
// the artist's setting) from false or zero. An empty non-nil Solo clears it.
type PreviewOptions struct {
	Revision       string
	Time           *float64
	Playing        *bool
	Resolution     *string
	QualityPercent *int
	Overdraw       *bool
	Moving         *bool
	Trigger        *string
	Parameters     vfx.ParameterValues
	Solo           []string
}

var previewResolutions = [...]string{
	effects.VFXFull: "full", effects.VFXHalf: "half", effects.VFXQuarter: "quarter", effects.VFXAdaptive: "adaptive",
}

func (o PreviewOptions) renderBudget(b effects.Budget) (effects.Budget, error) {
	if o.Resolution != nil {
		i := slices.Index(previewResolutions[:], *o.Resolution)
		if i < 0 {
			return b, errors.New("VFX resolution must be full, half, quarter or adaptive")
		}
		b.Resolution = rendering.VFXResolution(i)
	}
	if o.Overdraw != nil {
		b.Overdraw = *o.Overdraw
	}
	if o.QualityPercent != nil {
		switch n := *o.QualityPercent; n {
		case 25, 50, 75:
			b.FixedPercent = n
		case 100:
			b.FixedPercent = 0
		default:
			return b, errors.New("VFX qualityPercent must be 25, 50, 75 or 100")
		}
	}
	return b, nil
}

func (w *Workspace) changeRenderSettings(_ *document.Element) {
	resolution := w.element("previewResolution").UI.ToSelect().Value()
	overdraw := w.element("previewOverdraw").UI.ToCheckbox().IsChecked()
	quality, _ := strconv.Atoi(w.element("previewQuality").UI.ToSelect().Value())
	opts := PreviewOptions{Resolution: &resolution, Overdraw: &overdraw, QualityPercent: &quality}
	if err := w.Publish(&authoring.VFXDraft{}, opts, nil); err != nil {
		w.syncRenderSettings()
		w.fail(err)
	}
}

func (w *Workspace) syncRenderSettings() {
	w.element("previewResolution").UI.ToSelect().PickOptionByLabelWithoutEvent(previewResolutions[w.player.budget.Resolution])
	w.element("previewOverdraw").UI.ToCheckbox().SetCheckedWithoutEvent(w.player.budget.Overdraw)
	w.element("previewQuality").UI.ToSelect().PickOptionByLabelWithoutEvent(strconv.Itoa(w.player.qualityPercent()))
}

func (o PreviewOptions) check(f *vfx.Effect) error {
	if o.Time != nil && !(*o.Time >= 0 && *o.Time <= previewDuration(f)) {
		return fmt.Errorf("VFX time must be between 0 and %g seconds", previewDuration(f))
	}
	for _, name := range o.Solo {
		if _, ok := f.Layer(name); !ok {
			return fmt.Errorf("unknown VFX layer %q", name)
		}
	}
	return nil
}

func (w *Workspace) editing() bool {
	return w.gallery.open || w.IsBlurred || w.IsFocusedOnInput() || w.shift != nil || w.inspector.drag != nil || w.scene.wire.drag != nil
}

func (w *Workspace) sourcePath() string {
	if w.assetID == "" {
		return w.pendingPath
	}
	return w.ed.Cache().SourcePath(w.assetID)
}

// The saved file identity and the in-memory edits can change independently.
func (w *Workspace) revision() string {
	if w.model == nil {
		return ""
	}
	h := sha256.New()
	fmt.Fprintf(h, "%q %q %x %x", w.assetID, w.sourcePath(), sha256.Sum256(w.baseline), sha256.Sum256(w.model.Data()))
	return fmt.Sprintf("%x", h.Sum(nil))
}

// AutomationState is a copy. No editor or player references cross threads.
func (w *Workspace) AutomationState(source bool) (map[string]any, error) {
	if w.model == nil {
		return nil, errors.New("open an effect in VFX first")
	}
	p := &w.player
	live, dropped := p.stats(-1)
	solo, muted := []string{}, []string{}
	execution := make(map[string]any, len(p.filters))
	scheduled := []string{}
	layerQuality := make(map[string]any, len(p.filters))
	layerLighting := make(map[string]any)
	for i, f := range p.filters {
		execution[p.plan.LayerName(i)] = p.preview.LayerExecution(i)
		if p.preview.GPUEventSchedule(i) {
			scheduled = append(scheduled, p.plan.LayerName(i))
		}
		layerQuality[p.plan.LayerName(i)] = p.preview.LayerQualityPercent(i)
		if percent := p.preview.LayerLightingPercent(i); percent > 0 {
			layerLighting[p.plan.LayerName(i)] = percent
		}
		if f.solo {
			solo = append(solo, p.plan.LayerName(i))
		}
		if f.mute {
			muted = append(muted, p.plan.LayerName(i))
		}
	}
	state := map[string]any{
		"environment":        w.environment,
		"gpuScheduledLayers": scheduled,
		"stageEntity":        w.scene.entity, "volume": w.scene.volume, "sourcePosition": w.origin,
		"target": "vfx", "id": w.assetID, "path": w.sourcePath(),
		"galleryOpen": w.gallery.open, "galleryCount": len(w.gallery.variants),
		"dirty": w.model.Dirty(), "time": p.seconds(), "duration": p.duration, "playing": !p.paused,
		"seeking": p.seeking(), "moving": p.moving, "live": live, "dropped": dropped, "solo": solo, "muted": muted,
		"execution": execution, "trigger": p.trigger, "overrides": p.parameters.Clone(),
		"resolution": previewResolutions[p.budget.Resolution], "overdraw": p.budget.Overdraw,
		"qualityPercent": p.qualityPercent(), "layerQualityPercent": layerQuality,
		"layerLightingPercent": layerLighting,
		"reversed":             p.reversed,
	}
	if w.scene.entity != "" && w.scene.joint >= 0 {
		state["stageJoint"] = w.scene.joint
	}
	if source {
		state["revision"] = w.revision()
		state["data"] = bytes.Clone(w.model.Data())
		if w.assetID != "" {
			state["baseline"] = bytes.Clone(w.baseline)
		}
	}
	return state, nil
}

// Publish validates a private script draft, binds its textures and optionally
// saves before replacing anything visible. Only a snapshot of this document
// may update an unsaved revision. Switching assets starts a separate history.
func (w *Workspace) Publish(d *authoring.VFXDraft, o PreviewOptions, save func() error) error {
	current := o.Revision != "" || len(d.Data) == 0
	sameAsset := d.ID != "" && d.ID == w.assetID || d.Path != "" && d.Path == w.pendingPath
	if save != nil && !current && !sameAsset {
		return save() // Unrelated project asset, no changes to the workspace.
	}
	if w.editing() || w.capture != nil {
		return errors.New("finish the active VFX edit first")
	}
	if o.Revision != "" && o.Revision != w.revision() {
		return errors.New("VFX document changed, inspect and retry")
	}
	if o.Revision == "" && w.model != nil && w.model.Dirty() && len(d.Data) != 0 {
		return errors.New("unsaved VFX edits, use vfx.current before editing")
	}
	if d.ID != "" && save == nil {
		fs := w.ed.ProjectFileSystem()
		if w.ed.Cache().SourcePath(d.ID) != d.Path {
			return errors.New("VFX asset moved, reopen it")
		}
		if err := content_database.ValidateSourcePath(fs, d.Path); err != nil {
			return err
		}
		raw, err := fs.ReadFile(d.Path)
		if err != nil || !bytes.Equal(raw, d.Baseline) {
			return errors.New(conflictMessage)
		}
	}
	model, baseline := w.model, w.baseline
	// A fresh open may have found a disk change before the source watcher.
	// Start from those bytes rather than treating them as an unsaved edit.
	same := current || sameAsset && bytes.Equal(d.Baseline, w.baseline)
	var err error
	if !same {
		if d.ID == "" {
			model, err = vfxdoc.NewDraft(d.Data)
		} else {
			model, err = vfxdoc.New(d.Baseline)
		}
		if err != nil {
			return err
		}
		baseline = model.Data()
	}
	if model == nil {
		return errors.New("open an effect in VFX first")
	}
	if len(d.Data) != 0 && !bytes.Equal(d.Data, model.Data()) {
		model, err = model.WithSource(d.Data)
		if err != nil {
			return err
		}
	}
	if err := o.check(model.Effect()); err != nil {
		return err
	}
	if o.Trigger != nil && *o.Trigger != "" && !model.Plan().HasTrigger(*o.Trigger) {
		return fmt.Errorf("unknown VFX trigger %q", *o.Trigger)
	}
	if err := o.Parameters.Validate(model.Plan()); err != nil {
		return err
	}
	budget, err := o.renderBudget(w.player.budget)
	if err != nil {
		return err
	}
	var next *effects.Playback
	if model != w.model || budget != w.player.budget {
		next, err = effects.NewBudgeted(w.Host, model.Plan(), budget)
		if err != nil {
			return err
		}
	}
	if save != nil {
		if err := save(); err != nil {
			if next != nil {
				next.Close()
			}
			return err
		}
		model.MarkSaved()
		baseline = model.Data()
	}
	if next != nil {
		w.player.budget = budget
		w.player.install(next, model.Plan(), !same)
		w.syncRenderSettings()
	}
	if model != w.model || save != nil {
		w.installSource(d.ID, model, baseline, !same)
		if d.ID == "" {
			w.pendingPath = d.Path
		}
	}
	w.endComparison()
	if o.Time != nil {
		w.player.seek(*o.Time)
	}
	if o.Playing != nil {
		w.player.paused = !*o.Playing
	}
	if o.Moving != nil {
		w.player.setMoving(*o.Moving)
	}
	if o.Trigger != nil {
		w.player.setTrigger(*o.Trigger)
		w.refreshPending = true
	}
	if o.Parameters != nil {
		if err := w.player.setParameters(o.Parameters); err != nil {
			return err
		}
		w.refreshPending = true
	}
	if o.Solo != nil {
		for i := range w.player.filters {
			w.player.filters[i].solo = slices.Contains(o.Solo, model.Plan().LayerName(i))
		}
		w.player.applyVisibility()
		w.refreshPending = true
	}
	if save != nil {
		w.message(w.Host.Messages.FormatLabel("editor.vfx.status.saved", "Saved {path}", localization.Args{"path": d.Path}))
	} else {
		w.message(w.Host.Messages.Label("editor.vfx.previewUpdated", "Preview updated"))
	}
	return nil
}
