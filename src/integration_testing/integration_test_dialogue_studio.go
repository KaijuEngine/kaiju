//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/dialoguestudio"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["dialogue-studio"] = testDialogueStudio }
func testDialogueStudio(h *engine.Host) {
	root := automationEditorFixture()
	ed, w, closeEditor, err := editor.IntegrationDialogueEditor(h, root)
	if err != nil {
		panic(err)
	}
	cleanup := func() { closeEditor(); _ = os.RemoveAll(root) }
	must := func(err error) {
		if err != nil {
			cleanup()
			panic(err)
		}
	}
	check := func(ok bool, msg string) {
		if !ok {
			e, _ := w.Doc.GetElementById("status")
			must(fmt.Errorf("dialogue-studio: %s (%s)", msg, e.InnerLabel().Text()))
		}
	}
	fs := ed.ProjectFileSystem()
	img := image.NewNRGBA(image.Rect(0, 0, 72, 72))
	for y := range 72 {
		for x := range 72 {
			c := color.NRGBA{35, 62, 85, 255}
			dx, dy := x-36, y-35
			switch {
			case y > 60 && dx*dx < 540:
				c = color.NRGBA{73, 188, 200, 255}
			case (dx+9)*(dx+9)+dy*dy < 12 || (dx-9)*(dx-9)+dy*dy < 12:
				c = color.NRGBA{12, 36, 51, 255}
			case dx*dx+dy*dy < 520 && y > 24:
				c = color.NRGBA{244, 186, 124, 255}
			case dx*dx+dy*dy < 750:
				c = color.NRGBA{119, 71, 64, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	must(png.Encode(&buf, img))
	must(fs.WriteFile("Content/Portrait.png", buf.Bytes(), 0644))
	must(ed.Cache().Build(fs))
	portrait, err := ed.Cache().Resolve("Content/Portrait.png")
	must(err)
	el := func(id string) *document.Element { e, ok := w.Doc.GetElementById(id); check(ok, id); return e }
	click := func(ids ...string) {
		for _, id := range ids {
			e := el(id)
			check(e.UI.IsActive(), "inactive "+id)
			e.UI.ExecuteEvent(ui.EventTypeClick)
		}
	}
	set := func(id, value string) {
		e := el(id)
		if id == "lineText" || id == "translation" {
			e.UI.ToTextArea().SetTextWithoutEvent(value)
		} else {
			e.UI.ToInput().SetTextWithoutEvent(value)
		}
		e.UI.ExecuteEvent(ui.EventTypeChange)
	}
	read := func(id string) string { return el(id).UI.ToTextArea().Text() }
	label := func(id string) string { return el(id).InnerLabel().Text() }
	follow := func(id string, idx int) {
		list := el(id)
		check(len(list.Children) > idx+1, "missing "+id)
		e := list.Children[idx+1]
		check(e.UI.IsActive(), "inactive "+id)
		e.UI.ExecuteEvent(ui.EventTypeClick)
	}
	capture := func(name string) {
		img, err := captureScreenshotImage(h)
		must(err)
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(img, ".cache/dialogue-"+name+".png"))
	}
	at := h.RunAfterFrames
	at(3, func() { must(ed.SelectWorkspace("dialogue")) })
	at(6, func() {
		click("new")
		check(w.Path() == dialoguestudio.DefaultPath && w.Dirty(), "new file")
		check(ed.SetDialogueEnabled(false) != nil, "disabled plugin with unsaved edits")
		set("lineText", "Where should we go?")
		set("comment", "Opening")
		set("group", "Arrival")
		click("cast")
		set("actorID", "guide")
		click("addActor")
		set("actorName", "Kai")
		set("actorPortrait", portrait.Id())
		click("assignActor")
		check(el("character").UI.ToInput().Text() == "guide", "speaker")
		set("newID", "garden")
		click("addLine")
		set("lineText", "A quiet garden.")
		set("newID", "gate")
		click("addIf")
		set("ifFlag", "open")
		set("next", "garden")
		set("newID", "street")
		click("extendElse")
		set("lineText", "The street is busy.")
		click("start", "addChoice")
		set("response", "Try the gate")
		set("choiceNext", "gate")
		click("addChoice")
		set("response", "Take the road")
		set("choiceNext", "street")
		set("choiceFlag", "!open")
		click("apply", "save")
		check(!w.Dirty(), "initial save")
	})
	at(12, func() {
		capture("flow")
		follow("outgoing", 0)
		check(label("nodeTitle") == "gate", "choice navigation")
		follow("incoming", 0)
		check(label("nodeTitle") == "start", "incoming navigation")
		click("copy", "paste", "check")
		check(strings.Contains(label("report"), "1 warnings"), "unreachable clone")
		click("undo")
		check(label("nodeTitle") == "start", "undo clone")
		set("voice", "broken")
		set("sequence", "broken")
		click("save")
		check(w.Dirty() && strings.Contains(label("report"), "2 errors"), "missing references")
		click("undo", "locale")
		set("language", "es")
		click("openLanguage")
		set("translation", "¿Adónde vamos?")
		click("setTranslation")
		follow("localKeys", 1)
		set("translation", "Probar la puerta")
		click("setTranslation", "node", "save")
		check(!w.Dirty(), "localized save")
		click("script", "export")
		raw, err := dialoguestudio.ReadScript(fs, "Dialogue/Main.txt")
		must(err)
		check(strings.Contains(raw, "Probar la puerta"), "export")
		set("lineText", "Temporary edit")
		click("apply", "import")
		check(read("lineText") == "Where should we go?", "import")
		click("script", "save", "open")
		set("previewLocale", "es-MX")
		set("flags", "open")
		click("play")
		check(read("spoken") == "¿Adónde vamos?" && label("speaker") == "Kai", "localized line")
		check(len(el("replies").Children) == 2 && el("replies").Children[1].InnerLabel().Text() == "Probar la puerta", "filtered choices")
	})
	at(18, func() {
		capture("player")
		check(el("portrait").UI.IsActive(), "missing portrait")
		img, err := captureScreenshotImage(h)
		must(err)
		area := elementBoundsRectangle(h, img.Bounds(), el("portrait").UI)
		c := img.RGBAAt(area.Min.X+area.Dx()/2, area.Min.Y+area.Dy()/2)
		check(c.R > 210 && c.G > 145 && c.B < 170, fmt.Sprintf("missing portrait pixels %v", c))
		follow("replies", 0)
		check(read("spoken") == "A quiet garden.", "true condition")
		set("flags", "")
		click("restart")
		follow("replies", 0)
		check(read("spoken") == "The street is busy.", "false condition")
		click("restart")
		follow("replies", 1)
		check(read("spoken") == "The street is busy.", "second choice")
		click("edit")
		set("lineText", "A new opening.")
		click("save", "open")
		check(read("lineText") == "A new opening.", "saved text")
		set("lineText", "Where should we go?")
		click("save", "open")
		check(read("lineText") == "Where should we go?" && !w.Dirty(), "restored text")
	})
	at(23, func() {
		f, err := dialoguestudio.Open(fs, dialoguestudio.DefaultPath)
		must(err)
		check(len(f.Document.Nodes) == 4 && len(f.Document.Groups) == 1 && len(f.Document.Characters) == 1 && f.Document.Characters[0].Portrait == portrait.Id(), "graph persisted")
		project, err := authoring.Open(root, "")
		must(err)
		report, err := project.ValidateProject(context.Background())
		must(err)
		check(report.Valid && report.Materials == 0, fmt.Sprintf("validation %+v", report))
		project.Close()
		cleanup()
		fmt.Println("dialogue-studio passed, plugin guard, branches, localized choices, script exchange, diagnostics, edit/restore/reopen, 0/0 project materials")
		os.Exit(0)
	})
}
