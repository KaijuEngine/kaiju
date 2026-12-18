/******************************************************************************/
/* stage_workspace_texture_preview.go                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/editor_overlay/texture_preview"
	"kaijuengine.com/editor/project/project_database/content_database"
)

// PreviewTexture opens the read-only texture preview overlay for the given
// texture asset ID. Replacing an active preview keeps editor focus suspended
// until the overlay is dismissed.
func (w *StageWorkspace) PreviewTexture(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("texture asset id is required")
	}
	cc, err := w.ed.Cache().Read(id)
	if err != nil {
		return err
	}
	if cc.Config.Type != (content_database.Texture{}).TypeName() {
		return fmt.Errorf("asset %q is type %s, expected Texture", id, cc.Config.Type)
	}
	name := cc.Config.Name
	if name == "" {
		name = cc.Id()
	}
	w.tooltips.Hide()
	w.contentUI.tooltip.Hide()

	hadPreview := w.texturePreview != nil
	if prev := w.texturePreview; prev != nil {
		w.texturePreview = nil
		prev.CloseSilent()
	}
	if !hadPreview {
		w.ed.BlurInterface()
	}
	var ov *texture_preview.Overlay
	ov, err = texture_preview.Show(w.Host, texture_preview.Config{
		AssetID: cc.Id(),
		Name:    name,
		Filter:  texture_preview.FilterFromName(cc.Filter()),
		OnClose: func() {
			if w.texturePreview == ov {
				w.texturePreview = nil
			}
			w.ed.FocusInterface()
		},
	})
	if err != nil {
		w.ed.FocusInterface()
		return err
	}
	w.texturePreview = ov
	return nil
}

// CloseTexturePreview dismisses the active texture preview overlay, if any.
func (w *StageWorkspace) CloseTexturePreview() {
	if prev := w.texturePreview; prev != nil {
		prev.Close()
	}
}

// IsTexturePreviewOpen reports whether the Stage texture preview overlay is open.
func (w *StageWorkspace) IsTexturePreviewOpen() bool {
	return w.texturePreview != nil && w.texturePreview.IsOpen()
}

// TexturePreview returns the active texture preview overlay, or nil if closed.
func (w *StageWorkspace) TexturePreview() *texture_preview.Overlay {
	return w.texturePreview
}
