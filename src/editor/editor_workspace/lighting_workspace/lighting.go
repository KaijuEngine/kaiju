// Package lighting_workspace edits game lighting independently of Stage tools.
package lighting_workspace

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	common_workspace.CommonWorkspace
	ed           editor_workspace.WorkspaceEditorInterface
	base, config lighting.Config
	undo, redo   []lighting.Config
	stop         func()
	delay        float64
	invalid      bool
}

func (*Workspace) ID() string                         { return "lighting" }
func (*Workspace) DisplayName() string                { return "Lighting" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }
func (w *Workspace) el(id string) *document.Element   { e, _ := w.Doc.GetElementById(id); return e }
func (w *Workspace) status(s string)                  { w.el("status").InnerLabel().SetText(s) }

var debugModes = []string{"off", "cascades", "contact"}
var numbers = []struct{ ID, Label string }{
	{"near", "Near range (m)"}, {"distance", "Shadow distance (m)"}, {"blend", "Transition (0 to 0.4)"}, {"contact", "Contact reach (m)"}, {"detail", "Shadow detail"}, {"radius", "Far cutoff (texels)"}, {"pages", "Pages per frame"}, {"azimuth", "Azimuth (degrees)"}, {"elevation", "Elevation (degrees)"},
}

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	callbacks := map[string]func(*document.Element){
		"preset": func(e *document.Element) { p, _ := lighting.Preset(e.Attribute("data-preset")); w.change(p, false) },
		"edit":   func(*document.Element) { w.edit() },
		"scope":  func(*document.Element) { w.refresh() },
		"undo":   func(*document.Element) { w.restore(&w.undo, &w.redo) },
		"redo":   func(*document.Element) { w.restore(&w.redo, &w.undo) },
		"save":   func(*document.Element) { w.save() },
		"reset": func(*document.Element) {
			s, t := w.scope()
			if s == "" && t == "" {
				w.change(lighting.Default().Default, false)
			} else {
				w.change(lighting.Profile{}, true)
			}
		},
		"reload": func(*document.Element) { w.reload() },
	}
	if err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/lighting_workspace.go.html", numbers, callbacks); err != nil {
		return err
	}
	options := func(id string, labels, values []string) {
		s := w.el(id).UI.ToSelect()
		for i, label := range labels {
			s.AddOption(label, values[i])
		}
		s.PickOptionWithoutEvent(0)
	}
	options("platform", []string{"All platforms", "Windows", "Linux", "macOS", "Android"}, []string{"", "windows", "linux", "darwin", "android"})
	options("memory", []string{"32 MiB", "64 MiB", "96 MiB"}, []string{"32", "64", "96"})
	options("debug", []string{"Shaded", "Cascades", "Contact"}, debugModes)
	return nil
}
func (w *Workspace) Open() {
	w.CommonOpen()
	v := w.ed.StageView()
	v.SetViewportUI(w.el("view").UI)
	v.Open()
	w.stop = w.Host.Window.GpuInstance.PrimaryDevice().ObserveGPUTiming()
	w.undo = nil
	w.redo = nil
	if w.Host.LightingProfiles.Default.MemoryMiB == 0 || v.SavedLighting.Default.MemoryMiB == 0 {
		w.reload()
	} else {
		w.config, w.base = w.Host.LightingProfiles, v.SavedLighting
		w.selectEffective(w.config)
		w.refresh()
		w.status("Live preview. Save to apply to the game.")
	}
	v.OnLightingChange = func(c lighting.Config, saved bool) {
		if saved {
			w.base = c
		}
		w.selectEffective(c)
		w.commit(c)
		w.status("Lighting updated by automation")
	}
}
func (w *Workspace) reload() {
	c, err := lighting.ReadProject(w.ed.ProjectFileSystem())
	if err != nil {
		w.status(err.Error())
		return
	}
	w.ed.StageView().SavedLighting = c
	w.base = c
	w.config = c
	w.undo = nil
	w.redo = nil
	w.Host.LightingProfiles = c
	w.selectEffective(c)
	w.refresh()
	w.status("Preview live. Save to apply to the game.")
}
func (w *Workspace) Close() {
	if w.stop != nil {
		w.stop()
		w.stop = nil
	}
	v := w.ed.StageView()
	v.OnLightingChange = nil
	v.PreviewLighting(w.config.Resolve(v.Manager().StageId(), runtime.GOOS))
	v.SetViewportUI(nil)
	v.Close()
	w.CommonClose()
}
func (w *Workspace) Shutdown() {
	if w.stop != nil {
		w.Close()
	}
	w.CommonShutdown()
}
func (w *Workspace) selectEffective(c lighting.Config) {
	s, t := c.Scope(w.ed.StageView().Manager().StageId(), runtime.GOOS)
	w.el("stage").UI.ToCheckbox().SetCheckedWithoutEvent(s != "")
	w.el("platform").UI.ToSelect().PickOptionWithoutEvent(slices.Index([]string{"", "windows", "linux", "darwin", "android"}, t))
}
func (w *Workspace) scope() (string, string) {
	stage := ""
	if w.el("stage").UI.ToCheckbox().IsChecked() {
		stage = w.ed.StageView().Manager().StageId()
	}
	return stage, w.el("platform").UI.ToSelect().Value()
}
func (w *Workspace) refresh() {
	w.invalid = false
	w.Host.LightingProfiles = w.config
	stage, platform := w.scope()
	p := w.config.Resolve(stage, platform)
	for i, val := range []matrix.Float{p.Near, p.Distance, p.Blend, p.Contact, p.Detail, p.MinRadius, matrix.Float(p.Pages), p.Azimuth, p.Elevation} {
		w.el(numbers[i].ID).UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(val), 'f', -1, 32))
	}
	for id, val := range map[string]bool{"enabled": p.Enabled, "stable": p.Stable, "cache": p.Cache, "sun": p.OverrideSun} {
		w.el(id).UI.ToCheckbox().SetCheckedWithoutEvent(val)
	}
	w.el("memory").UI.ToSelect().PickOptionWithoutEvent(p.MemoryMiB/32 - 1)
	w.el("debug").UI.ToSelect().PickOptionWithoutEvent(slices.Index(debugModes, p.Debug))
	w.ed.StageView().PreviewLighting(p)
	if stage == "" && w.el("stage").UI.ToCheckbox().IsChecked() {
		w.status("Save the stage before adding an override.")
	}
}
func (w *Workspace) edit() {
	w.invalid = true
	var p lighting.Profile
	values := []*matrix.Float{&p.Near, &p.Distance, &p.Blend, &p.Contact, &p.Detail, &p.MinRadius, nil, &p.Azimuth, &p.Elevation}
	for i, f := range numbers {
		value := w.el(f.ID).UI.ToInput().Text()
		if f.ID == "pages" {
			n, err := strconv.Atoi(value)
			if err != nil {
				w.status("Enter a whole number of pages.")
				return
			}
			p.Pages = n
			continue
		}
		v, err := strconv.ParseFloat(value, 32)
		if err != nil {
			w.status("Enter a number for " + f.Label)
			return
		}
		*values[i] = matrix.Float(v)
	}
	p.Enabled = w.el("enabled").UI.ToCheckbox().IsChecked()
	p.Stable = w.el("stable").UI.ToCheckbox().IsChecked()
	p.Cache = w.el("cache").UI.ToCheckbox().IsChecked()
	p.OverrideSun = w.el("sun").UI.ToCheckbox().IsChecked()
	p.Debug = w.el("debug").UI.ToSelect().Value()
	p.MemoryMiB, _ = strconv.Atoi(w.el("memory").UI.ToSelect().Value())
	if err := p.Validate(); err != nil {
		w.status(err.Error())
		return
	}
	w.change(p, false)
}
func (w *Workspace) change(p lighting.Profile, remove bool) {
	s, t := w.scope()
	if s == "" && w.el("stage").UI.ToCheckbox().IsChecked() {
		w.status("Save the stage first.")
		return
	}
	w.commit(w.config.With(s, t, p, remove))
}
func (w *Workspace) commit(c lighting.Config) {
	w.undo = append(w.undo, w.config)
	if len(w.undo) > 64 {
		w.undo = w.undo[1:]
	}
	w.redo = nil
	w.config = c
	w.refresh()
	w.status("Unsaved preview")
}
func (w *Workspace) restore(from, to *[]lighting.Config) {
	if len(*from) == 0 {
		return
	}
	*to = append(*to, w.config)
	i := len(*from) - 1
	w.config = (*from)[i]
	*from = (*from)[:i]
	w.refresh()
	w.status("Review and save to apply")
}
func (w *Workspace) save() {
	if w.invalid {
		w.status("Fix the invalid value before saving.")
		return
	}
	d := authoring.Document{Files: w.ed.ProjectFileSystem()}
	if err := d.SaveLighting(w.base, w.config); err != nil {
		w.status(err.Error())
		return
	}
	w.base = w.config
	w.ed.StageView().SavedLighting = w.config
	w.Host.LightingProfiles = w.config
	w.status("Saved game lighting")
}
func (w *Workspace) Update(dt float64) {
	if w.IsBlurred || w.UiMan.IsUpdateDisabled() {
		return
	}
	v := w.ed.StageView()
	if !w.UiMan.Group.HasRequests() && !w.IsFocusedOnInput() {
		v.Update(dt, w.ed.Project())
	}
	w.delay -= dt
	if w.delay <= 0 {
		w.delay = .3
		t := w.Host.Window.GpuInstance.PrimaryDevice().GPUTiming()
		_, platform := w.scope()
		if platform == "" {
			platform = runtime.GOOS
		}
		var cached, deferred int
		for _, c := range t.ShadowCache {
			cached += int(c.Cached)
			deferred += int(c.Deferred)
		}
		if !t.Supported || t.Sequence == 0 || t.Duration == 0 {
			w.el("timing").InnerLabel().SetText("Waiting for Vulkan timestamps")
			return
		}
		w.el("timing").InnerLabel().SetText(fmt.Sprintf("%s   /   %.2f ms GPU   /   %d pages   /   %d cached   /   %d deferred   /   game %d MiB", platform, float64(t.Duration)/1e6, t.ShadowPagesUpdated, cached, deferred, w.config.CapacityFor(platform)*32))
	}
}
