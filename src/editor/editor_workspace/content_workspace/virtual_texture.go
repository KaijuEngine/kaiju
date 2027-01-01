package content_workspace

import (
	"context"
	"errors"
	"fmt"

	"kaijuengine.com/localization"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
)

func virtualTextureDiagnostic(messages *localization.Messages, err error) string {
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		text := cause.Error()
		switch {
		case text == "select a <name>.1001.<extension> source for a UDIM set":
			return messages.Label("editor.content.texture.udimName", "Choose a UDIM source named like Stone.1001.png.")
		case strings.HasPrefix(text, "missing UDIM base tile "):
			return messages.FormatLabel("editor.content.texture.udimBase", "Missing UDIM base tile {path}.", localization.Args{"path": strings.TrimPrefix(text, "missing UDIM base tile ")})
		case strings.HasSuffix(text, "exceeds the 65536 texel limit on one axis"):
			return messages.Label("editor.content.texture.udimLarge", "The UDIM set exceeds 65536 texels on one axis.")
		case strings.HasPrefix(text, "duplicate UDIM tile "):
			number, path, _ := strings.Cut(strings.TrimPrefix(text, "duplicate UDIM tile "), " for ")
			return messages.FormatLabel("editor.content.texture.udimDuplicate", "Duplicate UDIM tile {number} for {path}.", localization.Args{"number": number, "path": path})
		case strings.HasPrefix(text, "streaming virtual textures require 8-bit channels, got "):
			return messages.FormatLabel("editor.content.texture.channelDepth", "Streaming virtual textures require 8-bit channels. Found {format}.", localization.Args{"format": strings.TrimPrefix(text, "streaming virtual textures require 8-bit channels, got ")})
		case strings.HasPrefix(text, "unsupported virtual texture dimensions "):
			return messages.FormatLabel("editor.content.texture.dimensions", "Unsupported virtual texture dimensions: {size}.", localization.Args{"size": strings.TrimPrefix(text, "unsupported virtual texture dimensions ")})
		case strings.HasPrefix(text, "content changed during conversion"), strings.HasSuffix(text, "refresh the content index"), strings.HasSuffix(text, "changed while building streaming bindings"):
			return messages.Label("editor.content.texture.changed", "The source changed. Refresh Content and try again.")
		}
	}
	slog.Warn("Virtual texture inspection", "error", err)
	return messages.Label("editor.content.texture.failed", "Check the source texture and its settings. See the editor log for details.")
}

func (w *ContentWorkspace) showVirtualTexture(cc db.CachedContent) {
	visible := cc.CanSetVirtualTexture()
	w.el("virtualTextureSettings").UI.SetVisibility(visible)
	if !visible {
		return
	}
	mode := w.el("virtualTextureMode").UI.ToSelect()
	mode.ClearOptions()
	mode.AddOption(w.Host.Messages.Label("editor.content.off", "Off"), "off")
	mode.AddOption(w.Host.Messages.Label("editor.content.srgbColor", "sRGB color"), "srgb")
	mode.AddOption(w.Host.Messages.Label("editor.content.linearData", "Linear data"), "linear")
	mode.AddOption(w.Host.Messages.Label("editor.content.normalMap", "Normal map"), "normal")
	if cc.CanSetUDIM() {
		mode.AddOption(w.Host.Messages.Label("editor.content.udimSrgbColor", "UDIM · sRGB color"), "udim-srgb")
		mode.AddOption(w.Host.Messages.Label("editor.content.udimLinearData", "UDIM · Linear data"), "udim-linear")
		mode.AddOption(w.Host.Messages.Label("editor.content.udimNormalMap", "UDIM · Normal map"), "udim-normal")
	}
	mode.PickOptionByLabelWithoutEvent(cc.VirtualTextureMode())
	mode.SetDisabled(w.cancelTextureBuild != nil)
	status := w.Host.Messages.Label("editor.content.useTheOrdinaryTexture", "Use the ordinary texture")
	if w.cancelTextureBuild != nil {
		status = w.Host.Messages.Label("editor.content.updatingStreamingPagesAndMaterials", "Updating streaming pages and materials…")
	} else if cc.Config.VirtualTexture != "" {
		status = w.Host.Messages.Label("editor.content.streamTilesAndKeepTheOrdinaryTextureFor", "Stream tiles and keep the ordinary texture for fallback")
		if cc.ImportError() != nil {
			status = virtualTextureDiagnostic(w.Host.Messages, cc.ImportError())
		} else if set, err := cc.UDIMInfo(w.pfs); err != nil {
			status = virtualTextureDiagnostic(w.Host.Messages, err)
		} else if set != nil {
			status = w.Host.Messages.FormatLabel("editor.content.texture.udim", "UDIM files: {count} · {grid} grid · {size} px", localization.Args{"count": len(set.Tiles), "grid": fmt.Sprintf("%d × %d", set.Columns, set.Rows), "size": fmt.Sprintf("%d × %d", set.Width, set.Height)})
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
	w.el("virtualTextureStatus").InnerLabel().SetText(w.Host.Messages.Label("editor.content.updatingStreamingPagesAndMaterials", "Updating streaming pages and materials…"))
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
						w.el("virtualTextureStatus").InnerLabel().SetText(virtualTextureDiagnostic(w.Host.Messages, err))
					}
				}
			}
		})
	}()
}
