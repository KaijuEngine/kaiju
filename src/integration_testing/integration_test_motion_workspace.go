//go:build debug && editor

package integration_testing

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace/motion_workspace"
	"kaijuengine.com/engine"
	runtime "kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/hid"
)

func init() { tests["motion-workspace"] = testMotionWorkspace }

// Exercise the native UI as the artist between two automation publications,
// then compare the actual GPU attachment with a freshly loaded Content pose.
func testMotionWorkspace(h *engine.Host) {
	ed, err := newWorkspaceTestEditor(h)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	db := h.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = ed.ProjectFileSystem()
	w := new(motion_workspace.Workspace)
	must(w.Initialize(ed))
	w.Open()
	h.Updater.AddUpdate(w.Update)
	type obj = map[string]any
	data := []byte(`{
 "version":1,"width":960,"height":540,"duration":3,"fps":60,
 "background":"#0B101A",
 "shapes":[
 {"type":"rect","id":"card","x":95,"y":130,"width":770,"height":280,"radius":14,"fill":{"linear":["#142237","#172C3C"]}},
 {"type":"text","id":"heading","x":480,"y":237,"text":"SIGNAL","size":60,"bold":true,"tracking":4,"fill":"#F7F5ED"},
 {"type":"line","id":"beam","x":172,"y":295,"x2":788,"y2":295,"stroke":"#61EDDE","strokeWidth":4,"glow":{"color":"#61EDDE88","blur":6}},
 {"type":"text","id":"caption","x":172,"y":340,"text":"RELAY   /   07","size":22,"font":"JetBrainsMono-Regular","align":"left","fill":"#61EDDE"},
 {"type":"text","id":"value","x":788,"y":340,"text":"0","size":30,"align":"right"}],
 "moments":[{"id":"Impact","time":0.9},{"id":"Readout","time":1.25},{"id":"Hold","time":2.5}],
 "tracks":[
 {"id":"rise","target":"heading","property":"y","from":64,"to":0,"unit":"glyph","spread":0.35,"duration":0.4,"endAt":"Impact","ease":"outExpo"},
 {"id":"fade","target":"heading","property":"opacity","from":0,"to":1,"unit":"glyph","spread":0.35,"duration":0.4,"endAt":"Impact"},
 {"id":"sweep","target":"beam","property":"trimEnd","from":0,"to":1,"duration":0.8,"endAt":"Impact"},
 {"id":"count","target":"value","property":"number","from":0,"to":94,"duration":0.6,"startAt":"Readout"}]}`)
	el := func(id string) *ui.UI {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic(id)
		}
		return e.UI
	}
	submit := func(id, s string) {
		u := el(id)
		u.ToInput().SetTextWithoutEvent(s)
		u.ExecuteEvent(ui.EventTypeSubmit)
	}
	state := func() obj { a, err := w.AutomationState(); must(err); return a }
	capture := func(name string) {
		img, err := captureScreenshotImage(h)
		must(err)
		must(os.MkdirAll(".cache/motion-workspace", 0755))
		must(writeScreenshotImage(img, ".cache/motion-workspace/"+name+".png"))
	}
	var saved string
	steps := []func(){
		func() {
			must(w.Publish(authoring.MotionSource{}, data, "", obj{"select": "heading", "track": "rise", "time": 1.9}, nil))
		},
		func() {
			if el("propValue1").ToInput().Text() != "SIGNAL" {
				panic("missing title input")
			}
			submit("propValue1", "SIGNAL ACQUIRED")
		},
		func() { submit("mtSpread", "0.25") },
		func() {
			capture("artist")
			a := state()
			d, err := motiondoc.New(a["data"].([]byte))
			must(err)
			d, err = d.Apply(d.Revision(), []motiondoc.Edit{{Op: "shape.update", ID: "beam", Values: obj{"strokeWidth": 8}}})
			must(err)
			must(w.Publish(authoring.MotionSource{}, d.Data(), a["editorRevision"].(string), obj{"propose": true}, nil))
		},
		func() {
			capture("review")
			el("changesMotion").ExecuteEvent(ui.EventTypeClick)
		},
		func() {
			capture("changes")
			if state()["viewingChanges"] != true {
				panic("review changes missing")
			}
			h.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
		},
		func() {
			h.Window.Keyboard.SetKeyUp(hid.KeyboardKeyEscape)
			if state()["viewingChanges"] == true || state()["proposal"] != true {
				panic("Escape must return to proposal preview")
			}
			a := state()
			must(w.Publish(authoring.MotionSource{}, nil, a["editorRevision"].(string), obj{"review": "accept"}, nil))
			must(w.Save(false))
			saved = state()["id"].(string)
			db.SetProjectContentIndex(ed.Cache().List())
			w.OpenAsset(saved)
		},
		func() {
			a := state()
			doc, err := runtime.Decode(a["data"].([]byte))
			must(err)
			shapes := doc["shapes"].([]any)
			if shapes[1].(obj)["text"] != "SIGNAL ACQUIRED" || shapes[2].(obj)["strokeWidth"] != float64(8) || doc["tracks"].([]any)[0].(obj)["spread"] != .25 || w.Dirty() {
				panic("artist or AI edit lost")
			}
			must(w.Publish(authoring.MotionSource{}, nil, a["editorRevision"].(string), obj{"time": 1.9, "select": "heading", "track": "rise"}, nil))
		},
		func() {
			capture("reopened")
			c, err := runtime.Load(db, saved, nil)
			must(err)
			tex := el("motionImage").ToPanel().Background()
			if tex == nil || tex.Width != 960 {
				panic("motion output not bound")
			}
			img, err := c.Canvas.PreviewAt(context.Background(), 960, 540, 1.9)
			must(err)
			checkMotionAttachment(h, tex, img)
			c.Canvas.Close()
			submit("propValue1", "SIGNAL")
			must(w.Save(false))
			w.OpenAsset(saved)
		},
		func() {
			var doc obj
			must(json.Unmarshal(state()["data"].([]byte), &doc))
			if doc["shapes"].([]any)[1].(obj)["text"] != "SIGNAL" {
				panic("restore failed")
			}
			fmt.Println("motion-workspace: published, edited, reviewed, reopened, compared and restored")
			w.Shutdown()
			ed.cleanup()
			os.Exit(0)
		},
	}
	var run func(int)
	run = func(i int) { h.RunAfterFrames(12, func() { steps[i](); run(i + 1) }) }
	run(0)
}
