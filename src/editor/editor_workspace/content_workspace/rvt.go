package content_workspace

import (
	"context"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	vt "kaijuengine.com/rendering/virtual_texture"
)

type rvtDialog struct {
	w       *ContentWorkspace
	src     authoring.RVTSource
	manager ui.Manager
	doc     *document.Document
	key     hid.KeyCallbackId
}

func (w *ContentWorkspace) newRVT(*document.Element) {
	dir := w.cache.Destination()
	w.prompt("New Runtime Virtual Texture", dir, "Terrain", func(name string) error {
		if !filepath.IsLocal(name) || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
			return fmt.Errorf("invalid RVT name %q", name)
		}
		file := path.Join(dir, strings.TrimSuffix(name, ".rvt")+".rvt")
		if w.pfs.FileExists(file) {
			return fmt.Errorf("%s already exists", file)
		}
		w.editRVT("", file)
		return nil
	})
}

func (w *ContentWorkspace) editRVT(id, file string) {
	if w.rvt != nil {
		return
	}
	model := authoring.Document{Files: w.pfs, Cache: w.cache}
	src, err := model.OpenRVT("", id)
	if err != nil {
		slog.Error("Opening RVT", "error", err)
		return
	}
	if id == "" {
		src.Path = file
	}
	d := &rvtDialog{w: w, src: src}
	d.manager.Init(w.Host)
	d.doc, err = markup.DocumentFromHTMLAsset(&d.manager, "editor/ui/overlay/rvt.go.html", src, map[string]func(*document.Element){
		"cancel": d.close, "save": func(*document.Element) { d.save() },
	})
	if err != nil {
		d.manager.Shutdown()
		slog.Error("Opening RVT dialog", "error", err)
		return
	}
	w.rvt = d
	w.editor.BlurInterface()
	d.el("error").UI.Hide()
	if src.Settings.Layout == vt.LayoutSurface {
		d.el("layout").UI.ToSelect().PickOptionWithoutEvent(1)
	} else if src.Settings.Layout == vt.LayoutExtended {
		d.el("layout").UI.ToSelect().PickOptionWithoutEvent(2)
	}
	d.key = w.Host.Window.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
		if d.doc.IsActive() && key == hid.KeyboardKeyEscape && (state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased) && !d.el("layout").UI.ToSelect().IsOpen() {
			w.Host.RunNextFrame(func() { d.close(nil) })
		}
	})
}

func (d *rvtDialog) el(id string) *document.Element { e, _ := d.doc.GetElementById(id); return e }
func (d *rvtDialog) close(*document.Element) {
	if d.w.rvt != d {
		return
	}
	d.w.rvt = nil
	d.w.Host.Window.Keyboard.RemoveKeyCallback(d.key)
	d.doc.Destroy()
	d.manager.Shutdown()
	d.w.editor.FocusInterface()
}
func (d *rvtDialog) draft() (authoring.RVTSource, error) {
	src := d.src
	cfg := &src.Settings
	cfg.Layout = d.el("layout").UI.ToSelect().Value()
	for _, f := range []struct {
		name string
		dest *int
	}{
		{"tileSize", &cfg.TileSize}, {"border", &cfg.Border}, {"virtualSide", &cfg.VirtualSide}, {"physicalSide", &cfg.PhysicalSide}, {"uploads", &cfg.UploadsPerFrame},
	} {
		num, err := strconv.Atoi(strings.TrimSpace(d.el(f.name).UI.ToInput().Text()))
		if err != nil {
			return src, fmt.Errorf("enter a whole number for %s", f.name)
		}
		*f.dest = num
	}
	return src, cfg.Validate()
}
func (d *rvtDialog) dirty() bool {
	src, err := d.draft()
	return err != nil || src.ID == "" || src != d.src
}
func (d *rvtDialog) save() error {
	src, err := d.draft()
	w := d.w
	if err == nil {
		model := authoring.Document{Files: w.pfs, Cache: w.cache}
		var out map[string]any
		out, err = model.SaveRVT(context.Background(), src)
		if err == nil {
			id := out["id"].(string)
			d.close(nil)
			if src.ID == "" {
				w.editor.Events().OnContentAdded.Execute([]string{id})
			} else {
				w.editor.Events().OnContentChangesSaved.Execute(id)
			}
			return nil
		}
	}
	d.el("error").InnerLabel().SetText(err.Error())
	d.el("error").UI.Show()
	return err
}
