//go:build editor && debug

package integration_testing

import (
	"os"
	"path/filepath"
	"strconv"

	"kaijuengine.com/editor"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["beacon"] = integrationBeacon }

// Open the project's ordinary effect in VFX. The region override is owned
// by the Stage and must remain effective when the particle path changes.
func integrationBeacon(host *engine.Host) {
	root, op := os.Getenv("KAIJU_SCENE2D_PROJECT"), os.Getenv("KAIJU_SCENE2D_EDIT")
	if !filepath.IsAbs(root) || filepath.Base(root) != "PixelHarbor" {
		panic("use TestScene2D for the beacon")
	}
	before, after := 0, 1
	switch op {
	case "restore":
		before, after = 1, 0
	case "check":
		after = 0
	case "edit":
	default:
		panic(op)
	}
	ed, w, cleanup, err := editor.IntegrationEffectEditor(host, root)
	if err != nil {
		panic(err)
	}
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing VFX control " + id)
		}
		return e
	}
	host.RunAfterFrames(5, func() {
		for _, asset := range ed.Cache().List() {
			if asset.Path == "Content/Beacon.vfx" {
				ed.Events().OnRequestOpenEffect.Execute(asset.Id())
				return
			}
		}
		panic("missing Beacon")
	})
	host.RunAfterFrames(14, func() {
		field := el("fxOffsetX").UI
		if x, err := strconv.ParseFloat(field.ToInput().Text(), 32); err != nil || x != float64(before) {
			panic("unexpected VFX offset " + field.ToInput().Text())
		}
		if before != after {
			field.ToInput().SetTextWithoutEvent(strconv.Itoa(after))
			field.ExecuteEvent(ui.EventTypeSubmit)
		}
	})
	host.RunAfterFrames(19, func() {
		if before != after {
			el("saveEffect").UI.ExecuteEvent(ui.EventTypeClick)
		}
	})
	host.RunAfterFrames(27, func() { cleanup(); os.Exit(0) })
}
