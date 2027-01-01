/******************************************************************************/
/* texture_sprite.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_workspace

import (
	"fmt"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_overlay/sprite_editor"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// Both shelves schedule a goroutine per tile. Limit concurrent SVG reads and
// rasterization so opening a large folder doesn't allocate all layers at once.
var svgPreviewSlots = make(chan struct{}, 2)

func LoadTileTexture(cache *rendering.TextureCache, cc *db.CachedContent) (*rendering.Texture, error) {
	if meta, ok := cc.SVGMetadata(); ok {
		svgPreviewSlots <- struct{}{}
		defer func() { <-svgPreviewSlots }()
		const edge = 256
		w, h, err := meta.RasterSize(0, 0)
		if err != nil {
			return nil, err
		}
		if max(w, h) > edge {
			if w >= h {
				return cache.SVG(cc.Id(), edge, 0, textures.TextureFilterLinear)
			}
			return cache.SVG(cc.Id(), 0, edge, textures.TextureFilterLinear)
		}
	}
	return cache.TextureWithPriority(cc.Id(), textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
}

func HasExpandableSprites(cc *db.CachedContent) bool {
	if cc == nil || cc.Missing || cc.Virtual || !cc.IsTexture() || cc.ImportError() != nil || cc.Config.Texture == nil {
		return false
	}
	return len(cc.Config.Texture.Sprites) > 0 || len(cc.Config.Texture.Animations) > 0
}

func formatTextureSpriteSummary(messages *localization.Messages, meta *textures.TextureMeta) string {
	if meta.IsEmpty() {
		return messages.Label("editor.content.noNineSliceOrSpritesConfigured", "No nine-slice or sprites configured")
	}
	var parts []string
	if meta.NineSlice.HasBorders() {
		ns := meta.NineSlice
		parts = append(parts, fmt.Sprintf("%s (%d,%d,%d,%d)", messages.Label("editor.content.nineSlice", "Nine-Slice"), ns.Left, ns.Top, ns.Right, ns.Bottom))
	}
	if len(meta.Sprites) > 0 {
		count := fmt.Sprintf("%d sprites", len(meta.Sprites))
		if messages.Locale() != "" {
			count = messages.Plural("editor.content.sprite.count", len(meta.Sprites), nil)
		}
		parts = append(parts, count)
	} else if meta.IsSprite {
		parts = append(parts, messages.Label("editor.vfx.sprite", "Sprite"))
	}
	if len(meta.Animations) > 0 {
		count := fmt.Sprintf("%d clips", len(meta.Animations))
		if messages.Locale() != "" {
			count = messages.Plural("editor.content.sprite.clipCount", len(meta.Animations), nil)
		}
		parts = append(parts, count)
	}
	if len(parts) == 0 {
		return messages.Label("editor.content.noNineSliceOrSpritesConfigured", "No nine-slice or sprites configured")
	}
	return strings.Join(parts, " • ")
}

func (w *ContentWorkspace) showTextureSpriteSettings(cc db.CachedContent) {
	visible := cc.CanSetTextureFilter()
	w.el("textureSpriteSettings").UI.SetVisibility(visible)
	if !visible {
		return
	}
	isSprite := cc.Config.Texture != nil && cc.Config.Texture.IsSprite
	w.el("textureIsSprite").UI.ToCheckbox().SetCheckedWithoutEvent(isSprite)
	w.el("textureSpriteSummary").InnerLabel().SetText(formatTextureSpriteSummary(w.Host.Messages, cc.Config.Texture))
}

func (w *ContentWorkspace) toggleTextureIsSprite(e *document.Element) {
	if len(w.selectedContent) != 1 {
		return
	}
	id := w.contentEntryId(w.selectedContent[0])
	cc, err := w.cache.Read(id)
	if err != nil || !cc.CanSetTextureFilter() {
		return
	}
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		meta = &textures.TextureMeta{}
	}
	meta.IsSprite = e.UI.ToCheckbox().IsChecked()
	w.saveTextureMeta(id, meta)
}

func (w *ContentWorkspace) openSpriteEditor(*document.Element) {
	if len(w.selectedContent) != 1 {
		return
	}
	id := w.contentEntryId(w.selectedContent[0])
	cc, err := w.cache.Read(id)
	if err != nil || !cc.CanSetTextureFilter() {
		return
	}
	w.openSpriteEditorFor(cc, "")
}

func (w *ContentWorkspace) openSpriteEditorFor(cc db.CachedContent, initialTab sprite_editor.TabMode) {
	raw, err := w.pfs.ReadFile(cc.ContentPath())
	if err != nil {
		slog.Error("reading texture for sprite editor", "path", cc.Path, "error", err)
		return
	}
	filter := textures.TextureFilterLinear
	if strings.EqualFold(cc.Filter(), "Nearest") {
		filter = textures.TextureFilterNearest
	}
	w.UiMan.DisableUpdate()
	_, err = sprite_editor.Show(w.Host, sprite_editor.Config{
		TextureName: cc.Config.Name,
		TextureData: raw,
		Filter:      filter,
		InitialMeta: cc.Config.Texture,
		InitialTab:  initialTab,
		OnSave: func(meta *textures.TextureMeta) {
			w.UiMan.EnableUpdate()
			w.saveTextureMeta(cc.Id(), meta)
		},
		OnCancel: func() {
			w.UiMan.EnableUpdate()
		},
	})
	if err != nil {
		w.UiMan.EnableUpdate()
		slog.Error("opening sprite editor", "id", cc.Id(), "error", err)
	}
}

func (w *ContentWorkspace) saveTextureMeta(id string, meta *textures.TextureMeta) {
	if err := w.cache.SetTextureMeta(w.pfs, id, meta); err != nil {
		slog.Error("saving texture metadata", "id", id, "error", err)
		return
	}
	if cc, err := w.cache.Read(id); err == nil {
		w.showTextureSpriteSettings(cc)
		if entry, ok := w.Doc.GetElementById(id); ok {
			hasChildren := HasExpandableSprites(&cc)
			entry.SetAttribute("data-has-submeshes", fmt.Sprintf("%t", hasChildren))
			entry.SetAttribute("data-loaded", "false")
			entry.SetAttribute("data-expanded", "false")
			if len(entry.Children) > 3 {
				entry.Children[3].InnerLabel().SetText("+")
			}
		}
		w.removeSpriteChildElements(id)
	}
	w.editor.Events().OnContentChangesSaved.Execute(id)
	w.editor.Events().OnContentRefreshed.Execute([]string{id})
	w.runFilter()
}

func (w *ContentWorkspace) removeSpriteChildElements(parentId string) {
	entries := w.Doc.GetElementsByGroup("entry")
	for _, e := range entries {
		if e.Attribute("data-parent-id") == parentId {
			w.Doc.RemoveElement(e)
		}
	}
}

// ResolveSpriteAtlasTexture reuses the parent entry's already-loaded atlas
// texture when available, falling back to a single TextureCache lookup.
func ResolveSpriteAtlasTexture(host *engine.Host, parentPreview *ui.Panel, cc *db.CachedContent) (*rendering.Texture, bool) {
	if parentPreview != nil {
		// Pixel coordinates refer to the full atlas, never a scaled SVG tile.
		if tex := parentPreview.Background(); tex != nil && tex.Key == cc.Id() && tex.Width > 0 && tex.Height > 0 {
			return tex, true
		}
	}
	tex, err := host.TextureCache().TextureWithPriority(cc.Id(), textures.TextureFilterLinear, rendering.TextureUploadPriorityHigh)
	if err != nil || tex == nil {
		return nil, false
	}
	return tex, true
}

// ApplySpriteUVPreview reuses the shared atlas texture and applies a tight UV
// crop for the given SpriteRect without allocating a separate thumbnail texture.
func ApplySpriteUVPreview(panel *ui.Panel, tex *rendering.Texture, isTransparent bool, sp textures.SpriteRect) {
	if panel == nil || tex == nil {
		return
	}
	panel.SetBackground(tex)
	if isTransparent {
		panel.SetUseBlending(true)
	}
	sd := panel.Base().ShaderData()
	sd.BorderLen = matrix.Vec2Zero()
	if tex.Width > 0 && tex.Height > 0 {
		uvs := sp.ShaderUVs(tex.Width, tex.Height)
		sd.UVs = matrix.NewVec4(uvs[0], uvs[1], uvs[2], uvs[3])
	}
}

// ExpandSprites inserts child entries for each SpriteRect and SpriteAnimation
// defined on a texture right after its parent entry, mirroring ExpandSubmeshes.
func ExpandSprites(ed editor_workspace.WorkspaceEditorInterface, doc *document.Document, template, parent *document.Element,
	parentPreview *ui.Panel,
	setupSprite func(*document.Element, *db.CachedContent, *rendering.Texture, bool, textures.SpriteRect),
	setupAnim func(*document.Element, *db.CachedContent, *rendering.Texture, bool, textures.SpriteAnimation)) {
	if parent.Attribute("data-loaded") == "true" {
		return
	}
	cc, err := ed.Cache().Read(parent.Attribute("data-content-id"))
	if err != nil || cc.Missing || cc.Config.Texture == nil {
		return
	}
	sprites := cc.Config.Texture.Sprites
	anims := cc.Config.Texture.Animations
	total := len(sprites) + len(anims)
	if total == 0 {
		return
	}
	tex, isTransparent := ResolveSpriteAtlasTexture(ed.Host(), parentPreview, &cc)
	container := parent.Parent.Value()
	order := make(map[*document.Element]int, len(container.Children)+total)
	for i, entry := range container.Children {
		order[entry] = i
	}
	children := doc.DuplicateElementRepeatWithoutApplyStyles(template, total)
	idx := 0
	for _, sp := range sprites {
		setupSprite(children[idx], &cc, tex, isTransparent, sp)
		order[children[idx]] = order[parent]
		idx++
	}
	for _, anim := range anims {
		setupAnim(children[idx], &cc, tex, isTransparent, anim)
		order[children[idx]] = order[parent]
		idx++
	}
	doc.SortChildrenWithoutApply(container, func(a, b *document.Element) int { return order[a] - order[b] })
	parent.SetAttribute("data-loaded", "true")
	doc.ApplyStyles()
}

func (w *ContentWorkspace) setupSpriteChildEntry(e *document.Element, cc *db.CachedContent, tex *rendering.Texture, isTransparent bool, sp textures.SpriteRect) {
	w.Doc.SetElementIdWithoutApplyStyles(e, cc.Id()+"#sprite:"+sp.Key)
	e.SetAttribute("data-content-id", cc.Id())
	e.SetAttribute("data-sprite-key", sp.Key)
	e.SetAttribute("data-parent-id", cc.Id())
	e.SetAttribute("data-type", strings.ToLower(cc.Config.Type))
	e.SetAttribute("data-expanded", "")
	e.SetAttribute("data-has-submeshes", "false")
	w.Doc.SetElementClassesWithoutApply(e, "entry", "meshChild")
	e.Children[1].InnerLabel().SetText(sp.Name)
	e.Children[4].InnerLabel().SetText(w.Host.Messages.Label("editor.vfx.sprite", "Sprite"))
	w.setMeshExpandVisible(e, false)
	if tex != nil {
		ApplySpriteUVPreview(entryPreview(e).UIPanel, tex, isTransparent, sp)
		w.setActive(e.Children[0], "art", "ready", true)
	}
}

func (w *ContentWorkspace) setupAnimChildEntry(e *document.Element, cc *db.CachedContent, tex *rendering.Texture, isTransparent bool, anim textures.SpriteAnimation) {
	w.Doc.SetElementIdWithoutApplyStyles(e, cc.Id()+"#clip:"+anim.Name)
	e.SetAttribute("data-content-id", cc.Id())
	e.SetAttribute("data-sprite-clip", anim.Name)
	e.SetAttribute("data-parent-id", cc.Id())
	e.SetAttribute("data-type", strings.ToLower(cc.Config.Type))
	e.SetAttribute("data-expanded", "")
	e.SetAttribute("data-has-submeshes", "false")
	w.Doc.SetElementClassesWithoutApply(e, "entry", "meshChild")
	e.Children[1].InnerLabel().SetText(anim.Name + " (" + w.Host.Messages.FormatLabel("editor.content.sprite.frameBadge", "{count}f", localization.Args{"count": len(anim.Frames)}) + ")")
	e.Children[4].InnerLabel().SetText(w.Host.Messages.Label("editor.anim.clip", "Clip"))
	w.setMeshExpandVisible(e, false)
	if tex != nil && len(anim.Frames) > 0 {
		if sp, ok := cc.Config.Texture.SpriteByKey(anim.Frames[0].SpriteKey); ok {
			ApplySpriteUVPreview(entryPreview(e).UIPanel, tex, isTransparent, sp)
			w.setActive(e.Children[0], "art", "ready", true)
		}
	}
}
