package vfx_workspace

import (
	"fmt"
	"log/slog"
	"time"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	common_workspace.CommonWorkspace
	ed            editor_workspace.WorkspaceEditorInterface
	subscription  events.Id
	preview       *effects.Playback
	label         *document.Element
	paused        bool
	wind, origin  matrix.Vec3
	source        string
	modified      time.Time
	poll          float64
	restoreCamera func()
}

func (*Workspace) ID() string                         { return "vfx" }
func (*Workspace) DisplayName() string                { return "VFX" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/effect_preview.go.html", nil, map[string]func(*document.Element){
		"restart": func(_ *document.Element) {
			if w.preview != nil {
				w.preview.Restart()
				w.setPaused(false)
			}
		},
		"pause": func(e *document.Element) { w.setPaused(!w.paused) },
		"wind": func(_ *document.Element) {
			if w.preview != nil {
				w.wind = w.wind.Negative()
				w.preview.SetWind(w.wind)
			}
		},
		"campfire": func(_ *document.Element) { w.load("") },
	})
	if err != nil {
		return err
	}
	w.label, _ = w.Doc.GetElementById("effectName")
	w.subscription = ed.Events().OnRequestOpenEffect.Add(func(id string) {
		if err := ed.SelectWorkspace(w.ID()); err != nil {
			slog.Error("opening VFX", "error", err)
			return
		}
		w.load(id)
	})
	return nil
}

func (w *Workspace) setPaused(paused bool) {
	w.paused = paused
	b, _ := w.Doc.GetElementById("playback")
	if paused {
		b.InnerLabel().SetText("Resume")
	} else {
		b.InnerLabel().SetText("Pause")
	}
}

func (w *Workspace) load(id string) {
	w.source = ""
	w.modified = time.Time{}
	if id == "" {
		w.replace(vfx.Campfire())
		return
	}
	w.source = w.ed.Cache().SourcePath(id)
	if w.source == "" {
		w.replace(effects.Load(w.Host, id))
		return
	}
	w.reload()
}

// A partially written source must never tear down a working preview.
func (w *Workspace) reload() {
	fs := w.ed.ProjectFileSystem()
	info, err := fs.Stat(w.source)
	if err != nil || info.ModTime().Equal(w.modified) {
		return
	}
	data, err := fs.ReadFile(w.source)
	if err != nil {
		return
	}
	w.modified = info.ModTime()
	w.replace(vfx.Parse(data))
}

func (w *Workspace) replace(plan *vfx.Plan, err error) {
	var next *effects.Playback
	if err == nil {
		next, err = effects.New(w.Host, plan)
	}
	if err != nil {
		w.label.InnerLabel().SetText("Preview error - see log")
		slog.Error("compiling VFX preview", "source", w.source, "error", err)
		return
	}
	if w.preview != nil {
		w.preview.Close()
	}
	w.preview = next
	w.wind = plan.Wind()
	w.setPaused(false)
	w.label.InnerLabel().SetText(fmt.Sprintf("%s  /  %d layers", plan.Name(), plan.Layers()))
}

func (w *Workspace) Open() {
	w.CommonOpen()
	w.ed.StageView().Open()
	w.origin = w.Host.PrimaryCamera().LookAt()
	if c, ok := w.Host.PrimaryCamera().(*cameras.TurntableCamera); ok && w.restoreCamera == nil {
		yaw, pitch, zoom, target := matrix.Rad2Deg(c.Yaw()), matrix.Rad2Deg(c.Pitch()), c.Zoom(), c.LookAt()
		w.restoreCamera = func() { c.SetYawPitchZoom(yaw, pitch, zoom); c.SetLookAt(target) }
		c.SetYawPitchZoom(0, -9, 4.4)
		c.SetLookAt(w.origin.Add(matrix.Vec3{0, 1, 0}))
	}
	if w.preview == nil {
		w.load("")
	} else {
		w.preview.SetVisible(true)
	}
}

func (w *Workspace) Close() {
	if w.restoreCamera != nil {
		w.restoreCamera()
		w.restoreCamera = nil
	}
	w.CommonClose()
	w.ed.StageView().Close()
	if w.preview != nil {
		w.preview.SetVisible(false)
	}
}

func (w *Workspace) Shutdown() {
	if w.restoreCamera != nil {
		w.restoreCamera()
		w.restoreCamera = nil
	}
	if w.ed != nil {
		w.ed.Events().OnRequestOpenEffect.Remove(w.subscription)
	}
	if w.preview != nil {
		w.preview.Close()
		w.preview = nil
	}
	w.CommonShutdown()
}

func (w *Workspace) Update(dt float64) {
	if w.UiMan.IsUpdateDisabled() || w.IsBlurred {
		return
	}
	w.poll -= dt
	if w.source != "" && w.poll <= 0 {
		w.poll = .25
		w.reload()
	}
	if !w.paused && w.preview != nil {
		w.preview.Step(dt, w.origin)
	}
	if !w.UiMan.Group.HasRequests() {
		w.ed.StageView().Update(dt, w.ed.Project())
	}
}
