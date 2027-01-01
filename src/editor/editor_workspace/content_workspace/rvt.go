package content_workspace

import (
	"context"
	"errors"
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
	"kaijuengine.com/localization"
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
	w.prompt(w.Host.Messages.Label("editor.content.newRuntimeVirtualTexture", "New Runtime Virtual Texture"), dir, "Terrain", func(name string) error {
		if !filepath.IsLocal(name) || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
			return errors.New(w.Host.Messages.FormatLabel("editor.content.rvt.name", "Invalid RVT name: {name}", localization.Args{"name": name}))
		}
		file := path.Join(dir, strings.TrimSuffix(name, ".rvt")+".rvt")
		if w.pfs.FileExists(file) {
			return errors.New(w.Host.Messages.FormatLabel("editor.content.rvt.exists", "{path} already exists.", localization.Args{"path": file}))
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
	messages := w.Host.Messages
	status := fmt.Sprintf("Saved low mips · %d levels · %d bytes.", src.BakedLevels, src.BakedBytes)
	if src.BakeIssue != "" {
		status = messages.Label("editor.content.compression.rvtInvalid", "Invalid bake.")
	} else if messages != nil {
		status = messages.Format("editor.content.compression.rvtSaved", localization.Args{"levels": src.BakedLevels, "bytes": src.BakedBytes})
	}
	page := struct {
		authoring.RVTSource
		BakeStatus string
	}{src, status}
	d.doc, err = markup.DocumentFromHTMLAsset(&d.manager, "editor/ui/overlay/rvt.go.html", page, map[string]func(*document.Element){
		"cancel": d.close, "save": func(*document.Element) { d.save() },
		"refreshRVT":        func(*document.Element) { d.refresh() },
		"toggleCompression": d.toggleCompression,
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
	switch src.Settings.EffectiveWriterMode() {
	case vt.WriterGPU:
		d.el("writerMode").UI.ToSelect().PickOptionWithoutEvent(1)
	case vt.WriterCPU:
		d.el("writerMode").UI.ToSelect().PickOptionWithoutEvent(2)
	}
	d.el("adaptive").UI.ToCheckbox().SetCheckedWithoutEvent(src.Settings.Adaptive)
	d.el("compression").UI.ToCheckbox().SetCheckedWithoutEvent(src.Settings.Compression)
	d.refresh()
	d.key = w.Host.Window.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
		if d.doc.IsActive() && key == hid.KeyboardKeyEscape && (state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased) &&
			!d.el("layout").UI.ToSelect().IsOpen() && !d.el("writerMode").UI.ToSelect().IsOpen() {
			w.Host.RunNextFrame(func() { d.close(nil) })
		}
	})
}

func (d *rvtDialog) el(id string) *document.Element { e, _ := d.doc.GetElementById(id); return e }

func (d *rvtDialog) toggleCompression(*document.Element) {
	if d.doc == nil {
		return
	}
	if d.el("compression").UI.ToCheckbox().IsChecked() {
		input := d.el("border").UI.ToInput()
		if n, err := strconv.Atoi(strings.TrimSpace(input.Text())); err == nil {
			cfg := vt.Asset{Border: n, Compression: true}
			cfg.AlignBorder()
			input.SetTextWithoutEvent(strconv.Itoa(cfg.Border))
		}
	}
	d.refresh()
}

func (d *rvtDialog) refresh() {
	if d.doc == nil {
		return
	}
	src, err := d.draft()
	if err != nil {
		d.el("summary").InnerLabel().SetText(err.Error())
		return
	}
	cfg := src.Settings
	resolution := cfg.VirtualSide * cfg.TileSize
	size := (cfg.TileSize + 2*cfg.Border) * cfg.PhysicalSide
	slots := cfg.PhysicalSide * cfg.PhysicalSide
	summary := fmt.Sprintf("Virtual %d² · Atlas %d² per layer · %d slots · %d px border", resolution, size, slots, cfg.Border)
	if messages := d.w.Host.Messages; messages != nil {
		summary = messages.Format("editor.content.compression.rvtSummary", localization.Args{"size": resolution, "atlas": size, "slots": slots, "border": cfg.Border})
	}
	d.el("summary").InnerLabel().SetText(summary)
	d.el("error").UI.Hide()
}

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

// Keep the renderer and project errors unchanged outside this dialog.
func rvtDiagnostic(messages *localization.Messages, err error) string {
	text := err.Error()
	switch text {
	case "RVT writer mode must be auto, gpu or cpu":
		return messages.Label("editor.content.rvt.writer", "RVT writer mode must be auto, gpu or cpu")
	case "RVT layout must be color-height, surface or extended":
		return messages.Label("editor.content.rvt.layout", "RVT layout must be color-height, surface or extended")
	case "RVT tile size must be a power of two from 8 to 256":
		return messages.Label("editor.content.rvt.tileSize", "RVT tile size must be a power of two from 8 to 256")
	case "RVT border must be 1 to 8 texels":
		return messages.Label("editor.content.rvt.border", "RVT border must be 1 to 8 texels")
	case "compressed RVT requires an even border for 4×4 blocks":
		return messages.Label("editor.content.rvt.even", "compressed RVT requires an even border for 4×4 blocks")
	case "RVT virtual side must be a power of two from 8 to 512 tiles":
		return messages.Label("editor.content.rvt.virtual", "RVT virtual side must be a power of two from 8 to 512 tiles")
	case "enable adaptive tables for more than 256 virtual tiles per side":
		return messages.Label("editor.content.rvt.adaptive", "enable adaptive tables for more than 256 virtual tiles per side")
	case "RVT physical side must be 2 to 32 tiles":
		return messages.Label("editor.content.rvt.physical", "RVT physical side must be 2 to 32 tiles")
	case "RVT physical atlas exceeds 4096 texels per side":
		return messages.Label("editor.content.rvt.atlas", "RVT physical atlas exceeds 4096 texels per side")
	case "RVT uploads per frame must be 1 to 1024":
		return messages.Label("editor.content.rvt.uploads", "RVT uploads per frame must be 1 to 1024")
	case "RVT source moved or changed, reopen before saving":
		return messages.Label("editor.content.rvt.reopen", "RVT source moved or changed, reopen before saving")
	case "expected a .rvt path under Content/":
		return messages.Label("editor.content.rvt.path", "expected a .rvt path under Content/")
	}
	if version, ok := strings.CutPrefix(text, "unsupported RVT version "); ok {
		return messages.FormatLabel("editor.content.rvt.version", "Unsupported RVT version {version}.", localization.Args{"version": version})
	}
	slog.Error("RVT validation or save", "error", err)
	return messages.Label("editor.content.rvt.save", "Could not save the RVT. Check the path and editor log.")
}

func (d *rvtDialog) draft() (authoring.RVTSource, error) {
	src := d.src
	cfg := &src.Settings
	cfg.Layout = d.el("layout").UI.ToSelect().Value()
	cfg.WriterMode = d.el("writerMode").UI.ToSelect().Value()
	cfg.Adaptive = d.el("adaptive").UI.ToCheckbox().IsChecked()
	cfg.Compression = d.el("compression").UI.ToCheckbox().IsChecked()
	for _, f := range []struct {
		name string
		dest *int
	}{
		{"tileSize", &cfg.TileSize}, {"border", &cfg.Border}, {"virtualSide", &cfg.VirtualSide}, {"physicalSide", &cfg.PhysicalSide}, {"uploads", &cfg.UploadsPerFrame},
	} {
		num, err := strconv.Atoi(strings.TrimSpace(d.el(f.name).UI.ToInput().Text()))
		if err != nil {
			messages := d.w.Host.Messages
			var field string
			switch f.name {
			case "tileSize":
				field = messages.Label("editor.content.tileSizeInTexels", "Tile size in texels")
			case "border":
				field = messages.Label("editor.content.borderInTexels", "Border in texels")
			case "virtualSide":
				field = messages.Label("editor.content.virtualTilesPerSide", "Virtual tiles per side")
			case "physicalSide":
				field = messages.Label("editor.content.residentTilesPerSide", "Resident tiles per side")
			case "uploads":
				field = messages.Label("editor.content.uploadsPerFrame", "Uploads per frame")
			}
			return src, errors.New(messages.FormatLabel("editor.content.rvt.whole", "Enter a whole number for {field}.", localization.Args{"field": field}))
		}
		*f.dest = num
	}
	cfg.AlignBorder()
	if err := cfg.Validate(); err != nil {
		return src, errors.New(rvtDiagnostic(d.w.Host.Messages, err))
	}
	return src, nil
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
		if err != nil {
			err = errors.New(rvtDiagnostic(w.Host.Messages, err))
		}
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
