//go:build debug && editor

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func init() { tests["stage-component-refresh"] = testStageComponentRefresh }

// Keep the same selection while discovery adds a field before an edited one.
// Both the visible controls and the pre-refresh undo action must target the
// new layout, without requiring a Stage reload.
func testStageComponentRefresh(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	if err := ed.contentPreview.Initialize(ed); err != nil {
		panic(err)
	}
	type Spinner struct{ Speed int }
	type Revised struct {
		Delay int `default:"3"`
		Speed int
	}
	first := codegen.GeneratedTypeFromValue("spinner", Spinner{})
	next := codegen.GeneratedTypeFromValue("spinner", Revised{})
	next.Name = first.Name
	ed.Project().PublishInspector([]codegen.GeneratedType{first})
	var details *document.Document
	previous := markup.InspectDocument
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = doc
		}
	}
	w := new(stage_workspace.StageWorkspace)
	err = w.Initialize(ed)
	markup.InspectDocument = previous
	if err != nil {
		panic(err)
	}
	w.Open()
	host.Updater.AddUpdate(w.Update)
	manager := ed.StageView().Manager()
	entity := manager.AddEntity("Rotor", matrix.Vec3Zero())
	entry := manager.AttachEntityData(entity, first)
	manager.ClearSelection()
	manager.SelectEntity(entity)
	controls := func(count int) []*document.Element {
		list, ok := details.GetElementById("boundEntityDataList")
		if !ok || len(list.Children) != 2 {
			panic("expected a single component in Stage details")
		}
		rows := list.Children[1].Children[1].Children
		if len(rows) != count {
			panic(fmt.Sprintf("got %d inspector fields, want %d", len(rows), count))
		}
		return rows
	}
	edit := func(row *document.Element, text string) {
		input := row.Children[1].Children[0].UI
		input.ToInput().SetTextWithoutEvent(text)
		input.ExecuteEvent(ui.EventTypeChange)
	}
	host.RunAfterFrames(8, func() {
		edit(controls(1)[0], "15")
		if entry.FieldValueByName("Speed") != 15 {
			panic("initial inspector edit failed")
		}
		ed.Project().PublishInspector([]codegen.GeneratedType{next})
	})
	host.RunAfterFrames(16, func() {
		check := func(delay, speed int) {
			rows := controls(2)
			for i, want := range []int{delay, speed} {
				got := rows[i].Children[1].Children[0].UI.ToInput().Text()
				if got != fmt.Sprint(want) || entry.FieldValue(entry.Fields[i].Idx) != want {
					panic(fmt.Sprintf("field %d shows %q, binding %+v, want %d", i, got, entry.BoundData, want))
				}
			}
		}
		check(3, 15)
		ed.History().Undo()
		check(3, 0)
		ed.History().Redo()
		check(3, 15)
		if err := manager.SetStageId("Refresh", ed.Cache()); err != nil {
			panic(err)
		}
		for _, delay := range []int{7, 3} {
			edit(controls(2)[0], fmt.Sprint(delay))
			check(delay, 15)
			if err := manager.SaveStage(ed.Cache(), ed.ProjectFileSystem()); err != nil {
				panic(err)
			}
			manager.ClearSelection()
			if err := manager.LoadStage(manager.StageId(), host, ed.Cache(), ed.Project()); err != nil {
				panic(err)
			}
			reopened := manager.List()[0]
			entry = reopened.DataBindingsByKey("spinner")[0]
			manager.SelectEntity(reopened)
			check(delay, 15)
		}
		w.Close()
		w.Shutdown()
		ed.cleanup()
		fmt.Println("Stage component refresh, undo, redo and save/reopen passed")
		os.Exit(0)
	})
}
