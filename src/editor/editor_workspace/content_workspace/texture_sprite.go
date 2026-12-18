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

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_overlay/sprite_editor"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func HasExpandableSprites(cc *db.CachedContent) bool {
	if cc == nil || cc.Missing || cc.Virtual || cc.Config.Type != (db.Texture{}).TypeName() || cc.Config.Texture == nil {
		return false
	}
	return len(cc.Config.Texture.Sprites) > 0 || len(cc.Config.Texture.Animations) > 0
}

func formatTextureSpriteSummary(meta *textures.TextureMeta) string {
	if meta.IsEmpty() {
		return "No nine-slice or sprites configured"
	}
	var parts []string
	if meta.NineSlice.HasBorders() {
		ns := meta.NineSlice
		parts = append(parts, fmt.Sprintf("9-slice (%d,%d,%d,%d)", ns.Left, ns.Top, ns.Right, ns.Bottom))
	}
	if len(meta.Sprites) > 0 {
		parts = append(parts, fmt.Sprintf("%d sprites", len(meta.Sprites)))
	} else if meta.IsSprite {
		parts = append(parts, "Sprite")
	}
	if len(meta.Animations) > 0 {
		parts = append(parts, fmt.Sprintf("%d clips", len(meta.Animations)))
	}
	if len(parts) == 0 {
		return "No nine-slice or sprites configured"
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
	w.el("textureSpriteSummary").InnerLabel().SetText(formatTextureSpriteSummary(cc.Config.Texture))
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
	if assets, ok := w.Host.AssetDatabase().(*editor_embedded_content.EditorContent); ok {
		assets.SetProjectContentIndex(w.cache.List())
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
	if sv := w.editor.StageView(); sv != nil {
		data_binding_renderer.ReloadSprites(w.Host, sv.Manager(), content_id.Texture(id))
	}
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

// ExpandSprites inserts child entries for each SpriteRect and SpriteAnimation
// defined on a texture right after its parent entry, mirroring ExpandSubmeshes.
func ExpandSprites(ed editor_workspace.WorkspaceEditorInterface, doc *document.Document, template, parent *document.Element,
	setupSprite func(*document.Element, *db.CachedContent, textures.SpriteRect),
	setupAnim func(*document.Element, *db.CachedContent, textures.SpriteAnimation)) {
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
	container := parent.Parent.Value()
	order := make(map[*document.Element]int, len(container.Children)+total)
	for i, entry := range container.Children {
		order[entry] = i
	}
	children := doc.DuplicateElementRepeatWithoutApplyStyles(template, total)
	idx := 0
	for _, sp := range sprites {
		setupSprite(children[idx], &cc, sp)
		order[children[idx]] = order[parent]
		idx++
	}
	for _, anim := range anims {
		setupAnim(children[idx], &cc, anim)
		order[children[idx]] = order[parent]
		idx++
	}
	doc.SortChildrenWithoutApply(container, func(a, b *document.Element) int { return order[a] - order[b] })
	parent.SetAttribute("data-loaded", "true")
	doc.ApplyStyles()
}

func (w *ContentWorkspace) setupSpriteChildEntry(e *document.Element, cc *db.CachedContent, sp textures.SpriteRect) {
	w.Doc.SetElementIdWithoutApplyStyles(e, cc.Id()+"#sprite:"+sp.Key)
	e.SetAttribute("data-content-id", cc.Id())
	e.SetAttribute("data-sprite-key", sp.Key)
	e.SetAttribute("data-parent-id", cc.Id())
	e.SetAttribute("data-type", strings.ToLower(cc.Config.Type))
	e.SetAttribute("data-expanded", "")
	e.SetAttribute("data-has-submeshes", "false")
	w.Doc.SetElementClassesWithoutApply(e, "entry", "meshChild")
	e.Children[1].InnerLabel().SetText(sp.Name)
	e.Children[4].InnerLabel().SetText("Sprite")
	w.applySpriteThumbnail(e, cc, sp)
}

func (w *ContentWorkspace) setupAnimChildEntry(e *document.Element, cc *db.CachedContent, anim textures.SpriteAnimation) {
	w.Doc.SetElementIdWithoutApplyStyles(e, cc.Id()+"#clip:"+anim.Name)
	e.SetAttribute("data-content-id", cc.Id())
	e.SetAttribute("data-sprite-clip", anim.Name)
	e.SetAttribute("data-parent-id", cc.Id())
	e.SetAttribute("data-type", strings.ToLower(cc.Config.Type))
	e.SetAttribute("data-expanded", "")
	e.SetAttribute("data-has-submeshes", "false")
	w.Doc.SetElementClassesWithoutApply(e, "entry", "meshChild")
	e.Children[1].InnerLabel().SetText(fmt.Sprintf("%s (%df)", anim.Name, len(anim.Frames)))
	e.Children[4].InnerLabel().SetText("Clip")
	if len(anim.Frames) > 0 {
		if sp, ok := cc.Config.Texture.SpriteByKey(anim.Frames[0].SpriteKey); ok {
			w.applySpriteThumbnail(e, cc, sp)
		}
	}
}

func (w *ContentWorkspace) applySpriteThumbnail(e *document.Element, cc *db.CachedContent, sp textures.SpriteRect) {
	filter := textures.TextureFilterLinear
	if strings.EqualFold(cc.Filter(), "Nearest") {
		filter = textures.TextureFilterNearest
	}
	tex, err := w.Host.TextureCache().TextureWithPriority(cc.Id(), filter, rendering.TextureUploadPriorityHigh)
	if err != nil || tex == nil || len(e.Children) == 0 || len(e.Children[0].Children) == 0 {
		return
	}
	imgEl := e.Children[0].Children[0]
	imgEl.UI.ToImage().SetTexture(tex)
	if tex.Width > 0 && tex.Height > 0 {
		uvs := sp.ShaderUVs(tex.Width, tex.Height)
		imgEl.UI.ShaderData().UVs = matrix.NewVec4(uvs[0], uvs[1], uvs[2], uvs[3])
	}
}
