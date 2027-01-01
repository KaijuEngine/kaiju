/******************************************************************************/
/* sprite_editor_history.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package sprite_editor

import (
	"maps"

	"kaijuengine.com/localization"
	"kaijuengine.com/rendering/textures"
)

const maxSpriteEditorHistory = 100

type spriteEditorSnapshot struct {
	label          string
	meta           *textures.TextureMeta
	selectedSprite int
	multiSelected  map[int]bool
	selectedAnim   int
}

type spriteEditorHistory struct {
	undo []spriteEditorSnapshot
	redo []spriteEditorSnapshot
}

func cloneSelection(src map[int]bool) map[int]bool {
	out := make(map[int]bool, len(src))
	maps.Copy(out, src)
	return out
}

func (h *spriteEditorHistory) Push(snap spriteEditorSnapshot) {
	h.undo = append(h.undo, snap)
	if len(h.undo) > maxSpriteEditorHistory {
		h.undo = h.undo[len(h.undo)-maxSpriteEditorHistory:]
	}
	h.redo = h.redo[:0]
}

func (h *spriteEditorHistory) Undo(current spriteEditorSnapshot) (spriteEditorSnapshot, bool) {
	if len(h.undo) == 0 {
		return spriteEditorSnapshot{}, false
	}
	prev := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	current.label = prev.label
	h.redo = append(h.redo, current)
	return prev, true
}

func (h *spriteEditorHistory) Redo(current spriteEditorSnapshot) (spriteEditorSnapshot, bool) {
	if len(h.redo) == 0 {
		return spriteEditorSnapshot{}, false
	}
	next := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	current.label = next.label
	h.undo = append(h.undo, current)
	return next, true
}

func (o *SpriteEditorOverlay) captureSnapshot(label string) spriteEditorSnapshot {
	return spriteEditorSnapshot{
		label:          label,
		meta:           o.meta.Clone(),
		selectedSprite: o.selectedSprite,
		multiSelected:  cloneSelection(o.multiSelected),
		selectedAnim:   o.selectedAnim,
	}
}

func (o *SpriteEditorOverlay) pushUndo(label string) {
	o.history.Push(o.captureSnapshot(label))
}

func (o *SpriteEditorOverlay) applySnapshot(snap spriteEditorSnapshot, selectionOnly bool) {
	o.meta = snap.meta.Clone()
	if o.meta == nil {
		o.meta = &textures.TextureMeta{}
	}
	o.selectedSprite = snap.selectedSprite
	o.multiSelected = cloneSelection(snap.multiSelected)
	o.selectedAnim = snap.selectedAnim

	if selectionOnly {
		o.ensureSelectedSpritePage()
		o.refreshSpriteSelectionUI()
		o.overlayDirty = true
		return
	}
	o.el("isSpriteCheck").UI.ToCheckbox().SetCheckedWithoutEvent(o.meta.IsSprite)
	o.rebuildSpriteList()
	o.rebuildAnimList()
	o.refreshNineSliceUI()
	o.layoutCanvas()
	o.overlayDirty = true
}

func (o *SpriteEditorOverlay) undo() {
	prevMetaJSON, _ := o.meta.MarshalCompact()
	snap, ok := o.history.Undo(o.captureSnapshot(""))
	if !ok {
		o.setStatus(o.host.Messages.Label("editor.content.nothingToUndo", "Nothing to undo"))
		return
	}
	nextMetaJSON, _ := snap.meta.MarshalCompact()
	o.applySnapshot(snap, prevMetaJSON == nextMetaJSON)
	if snap.label != "" {
		o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.undo", "Undid {action}", localization.Args{"action": snap.label}))
	} else {
		o.setStatus(o.host.Messages.Label("editor.content.undidChange", "Undid change"))
	}
}

func (o *SpriteEditorOverlay) redo() {
	prevMetaJSON, _ := o.meta.MarshalCompact()
	snap, ok := o.history.Redo(o.captureSnapshot(""))
	if !ok {
		o.setStatus(o.host.Messages.Label("editor.content.nothingToRedo", "Nothing to redo"))
		return
	}
	nextMetaJSON, _ := snap.meta.MarshalCompact()
	o.applySnapshot(snap, prevMetaJSON == nextMetaJSON)
	if snap.label != "" {
		o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.redo", "Redid {action}", localization.Args{"action": snap.label}))
	} else {
		o.setStatus(o.host.Messages.Label("editor.content.redidChange", "Redid change"))
	}
}
