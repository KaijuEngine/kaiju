package content_workspace

import (
	"context"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
)

func (w *ContentWorkspace) showVirtualTexture(cc db.CachedContent) {
	visible := cc.CanSetVirtualTexture()
	w.el("virtualTextureSettings").UI.SetVisibility(visible)
	if !visible {
		return
	}
	mode := w.el("virtualTextureMode").UI.ToSelect()
	mode.ClearOptions()
	mode.AddOption("Off", "off")
	mode.AddOption("sRGB color", "srgb")
	mode.AddOption("Linear data", "linear")
	mode.AddOption("Normal map", "normal")
	if cc.CanSetUDIM() {
		mode.AddOption("UDIM · sRGB color", "udim-srgb")
		mode.AddOption("UDIM · Linear data", "udim-linear")
		mode.AddOption("UDIM · Normal map", "udim-normal")
	}
	mode.PickOptionByLabelWithoutEvent(cc.VirtualTextureMode())
	mode.SetDisabled(w.cancelTextureBuild != nil)
	status := "Use the ordinary texture"
	if w.cancelTextureBuild != nil {
		status = "Updating streaming pages and materials…"
	} else if cc.Config.VirtualTexture != "" {
		status = "Stream tiles and keep the ordinary texture for fallback"
		if cc.ImportError() != nil {
			status = cc.ImportError().Error()
		} else if set, err := cc.UDIMInfo(w.pfs); err != nil {
			status = err.Error()
		} else if set != nil {
			status = fmt.Sprintf("%d UDIM files · %d × %d grid · %d × %d px", len(set.Tiles), set.Columns, set.Rows, set.Width, set.Height)
		}
	}
	w.el("virtualTextureStatus").InnerLabel().SetText(status)
}

func (w *ContentWorkspace) changeVirtualTexture(e *document.Element) {
	if len(w.selectedContent) != 1 || w.cancelTextureBuild != nil {
		return
	}
	id := w.contentEntryId(w.selectedContent[0])
	cc, err := w.cache.Read(id)
	mode := e.UI.ToSelect().Value()
	if err != nil || !cc.CanSetVirtualTexture() || mode == cc.VirtualTextureMode() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.cancelTextureBuild = cancel
	e.UI.ToSelect().SetDisabled(true)
	w.el("virtualTextureStatus").InnerLabel().SetText("Updating streaming pages and materials…")
	cache, root, host := w.cache, w.pfs, w.Host
	go func() {
		materials, err := cache.SetVirtualTexture(ctx, root, id, mode)
		host.RunOnMainThread(func() {
			defer cancel()
			if ctx.Err() != nil {
				return
			}
			w.cancelTextureBuild = nil
			if err != nil {
				slog.Error("updating streaming virtual texture", "id", id, "error", err)
			} else {
				w.editor.Events().OnContentChangesSaved.Execute(id)
				if err = editor_workspace.RefreshStreamingMaterials(w.editor, materials); err != nil {
					slog.Warn("streaming setting saved but material reload failed", "id", id, "error", err)
				}
			}
			if len(w.selectedContent) == 1 {
				selected := w.contentEntryId(w.selectedContent[0])
				if current, readErr := cache.Read(selected); readErr == nil {
					w.showVirtualTexture(current)
					if err != nil && selected == id {
						w.el("virtualTextureStatus").InnerLabel().SetText(err.Error())
					}
				}
			}
		})
	}()
}
