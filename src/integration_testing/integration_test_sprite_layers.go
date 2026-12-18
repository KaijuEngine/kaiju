//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"weak"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

func init() { tests["sprite-layers"] = integrationSpriteLayers }

// Exercise the actual toolbar, menu and undo stack in a disposable editor.
func integrationSpriteLayers(host *engine.Host) {
	root := automationEditorFixture()
	var stage, menu *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		switch filepath.Base(path) {
		case "stage_workspace.go.html":
			stage = doc
		case "context_menu.go.html":
			menu = doc
		}
	}
	ed, cleanup, err := editor.IntegrationToolEditor(host, root, editor_plugin.LuaExtension{})
	if err != nil {
		panic(err)
	}
	m := ed.StageView().Manager()
	add := func(name, layer string, order int32) *editor_stage_manager.StageEntity {
		e := m.AddEntity(name, matrix.Vec3{})
		d := renderer.SpriteRendererEntityData{Texture: assets.TextureSquare, LayerName: layer, Order: order, Size: matrix.Vec2{1, 1}, Opacity: 1, Tint: matrix.ColorWhite(), Parallax: matrix.Vec2{1, 1}}
		b := entity_data_binding.ToDataBinding("SpriteRendererEntityData", &d)
		b.Gen.RegisterKey = renderer.BindingKey()
		data_binding_renderer.Attached(&b, weak.Make(host), m, e)
		return e
	}
	front := add("Beacon", "Cast", 2)
	back := add("Traveler", "Cast", 0)
	bg := add("Background", "Backdrop", 0)
	open := func() {
		button, ok := stage.GetElementById("spriteOrderPanel")
		if !ok {
			panic("missing draw order button")
		}
		button.UI.ExecuteEvent(ui.EventTypeClick)
	}
	choose := func(text string) {
		if menu == nil {
			panic("menu not shown")
		}
		var labels []string
		for _, elm := range menu.GetElementsByClass("contextOption") {
			label := elm.InnerLabel().Text()
			labels = append(labels, label)
			if strings.Contains(label, text) {
				menu = nil
				elm.UI.ExecuteEvent(ui.EventTypeClick)
				return
			}
		}
		panic(fmt.Sprintf("missing layer menu item %q in %q", text, labels))
	}
	host.RunAfterFrames(8, func() {
		toggle, _ := stage.GetElementById("dimensionToggle")
		if toggle.UI.ToButton().Label().Text() == "3D" {
			toggle.UI.ExecuteEvent(ui.EventTypeClick)
		}
	})
	host.RunAfterFrames(12, func() {
		open()
		choose("0 · Cast")
		choose("Lock layer")
	})
	host.RunAfterFrames(16, func() {
		open()
		ed.History().Undo()
		if front.IsLocked() || back.IsLocked() {
			panic("layer lock undo failed")
		}
		ed.History().Redo()
		if !front.IsLocked() || !back.IsLocked() || bg.IsLocked() {
			panic("layer lock redo failed")
		}
		choose("0 · Cast")
		rows := menu.GetElementsByClass("contextOption")
		last := len(rows) - 1
		if last < 1 || !strings.Contains(rows[last-1].InnerLabel().Text(), "Beacon (locked)") || !strings.Contains(rows[last].InnerLabel().Text(), "Traveler (locked)") {
			panic("front-to-back order or lock state incorrect")
		}
		choose("Unlock layer")
	})
	host.RunAfterFrames(20, func() {
		open()
		choose("0 · Cast")
		choose("Isolate this layer")
	})
	host.RunAfterFrames(24, func() {
		if !bg.IsIsolatedOut() || front.IsIsolatedOut() {
			panic("isolated wrong layer")
		}
		open()
		choose("Show all sprite layers")
	})
	host.RunAfterFrames(28, func() {
		if bg.IsIsolatedOut() || front.IsLocked() {
			panic("did not restore layers")
		}
		markup.InspectDocument = nil
		cleanup()
		os.RemoveAll(root)
		fmt.Println("sprite-layers passed")
		os.Exit(0)
	})
}
