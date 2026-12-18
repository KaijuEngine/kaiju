package stage_workspace

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/rendering"
)

type spriteOrderRow struct {
	entity *editor_stage_manager.StageEntity
	order  rendering.DrawOrder
}

func (w *StageWorkspace) initSpriteOrderPanel() {
	w.viewElement("spriteOrderPanel").UI.AddEvent(ui.EventTypeClick, func() {
		w.showSpriteOrder(nil)
	})
}

func spriteOrderRows(m *editor_stage_manager.StageManager) []spriteOrderRow {
	var rows []spriteOrderRow
	for _, e := range m.Entities() {
		if e.IsDeleted() {
			continue
		}
		if order, ok := data_binding_renderer.SpriteOrder(e); ok {
			rows = append(rows, spriteOrderRow{e, order})
		}
	}
	slices.SortStableFunc(rows, func(a, b spriteOrderRow) int { return rendering.CompareDrawOrder(&b.order, &a.order) })
	return rows
}

// Use the existing scrolling Stage menu. Layers and their contents both list
// the frontmost item first, even when its underlying texture is shared.
func (w *StageWorkspace) showSpriteOrder(layer *editor_stage_manager.SpriteLayer) {
	if !w.isOpen {
		return
	}
	m := w.stageView.Manager()
	rows := spriteOrderRows(m)
	var options []context_menu.ContextMenuOption
	add := func(label string, call func()) {
		options = append(options, context_menu.ContextMenuOption{Label: label, Call: call})
	}
	active, isolated := m.IsolatedSpriteLayer()
	if layer != nil {
		add("Back to layers", func() { w.showSpriteOrder(nil) })
	}
	if isolated {
		add("Show all sprite layers", func() { m.IsolateSpriteLayer(nil) })
	}
	if layer == nil {
		seen := map[editor_stage_manager.SpriteLayer]bool{}
		for _, row := range rows {
			l := editor_stage_manager.SpriteLayer{Number: row.order.Layer, Name: row.order.LayerName}
			if seen[l] {
				continue
			}
			seen[l] = true
			name := l.Name
			if name == "" {
				name = "Default"
			}
			if isolated && l == active {
				name += " (isolated)"
			}
			add(fmt.Sprintf("%d · %s  ›", l.Number, name), func() { w.showSpriteOrder(&l) })
		}
		if len(rows) == 0 {
			add("No sprites on this Stage", func() {})
		}
	} else {
		members := slices.DeleteFunc(rows, func(r spriteOrderRow) bool { return r.order.Layer != layer.Number || r.order.LayerName != layer.Name })
		if !isolated || active != *layer {
			add("Isolate this layer", func() { m.IsolateSpriteLayer(layer) })
		}
		lock := slices.ContainsFunc(members, func(r spriteOrderRow) bool { return !r.entity.IsLocked() })
		label := "Unlock layer"
		if lock {
			label = "Lock layer"
		}
		add(label, func() {
			h := &hierarchyEntityChangeLock{manager: m, locked: lock}
			for _, member := range members {
				if member.entity.IsDeleted() || member.entity.IsDestroyed() {
					continue
				}
				h.entities = append(h.entities, member.entity)
				h.previous = append(h.previous, member.entity.IsLocked())
			}
			if len(h.entities) > 0 {
				w.ed.History().BeginTransaction()
				defer w.ed.History().CommitTransaction()
				w.ed.History().Add(h)
				h.Redo()
			}
		})
		for _, row := range members {
			e, o := row.entity, row.order
			label := fmt.Sprintf("%d · %s", o.Order, e.Name())
			if o.Group != "" {
				label = fmt.Sprintf("%d %s / %s", o.GroupOrder, o.Group, label)
			}
			if o.SortY {
				label += fmt.Sprintf(" · Y %.2f", o.Y)
			}
			if e.IsLocked() {
				label += " (locked)"
			}
			add(label, func() {
				if w.isOpen && !e.IsDeleted() && !e.IsDestroyed() && !e.IsLocked() {
					if e.IsIsolatedOut() {
						m.IsolateSpriteLayer(nil)
					}
					m.SelectEntities([]*editor_stage_manager.StageEntity{e}, editor_stage_manager.SelectionModeReplace)
				}
			})
		}
	}
	w.ed.BlurInterface()
	context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.ed.FocusInterface)
}
