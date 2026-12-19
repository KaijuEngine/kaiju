//go:build debug && editor

package integration_testing

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	player "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	"kaijuengine.com/matrix"
)

func init() { tests["stage-animation"] = testStageAnimation }

// Submit through Stage Details, then reopen the saved Stage in the editor
// and in an isolated simulation. No field is copied from the UI to the game.
func testStageAnimation(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	fs := ed.ProjectFileSystem()
	const source = `{"name":"Lift","duration":1,"tracks":[{"property":"position","axis":"y","keys":[{"time":0,"value":0},{"time":1,"value":4}]}]}`
	item, err := content_database.CreateDocumentAt(fs, ed.Cache(), "Content/Lift.kanim", []byte(source))
	must(err)
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	must(ed.contentPreview.Initialize(ed))
	ed.Project().LoadBuiltInBindings()
	var details *document.Document
	prev := markup.InspectDocument
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace_details.go.html" {
			details = d
		}
	}
	w := new(stage_workspace.StageWorkspace)
	must(w.Initialize(ed))
	markup.InspectDocument = prev
	w.Open()
	host.Updater.AddUpdate(w.Update)
	m := ed.StageView().Manager()
	must(m.SetStageId("LiftTest", ed.Cache()))
	e := m.AddEntity("Lift", matrix.Vec3Zero())
	bind := func(key string, value any) *entity_data_binding.EntityDataEntry {
		b := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(codegen.GeneratedTypeFromValue(key, value))
		e.AddDataBinding(b)
		return b
	}
	bind(player.PlayerBindingKey(), player.AnimationPlayer{})
	clip := bind(player.ClipBindingKey(), player.AnimationClip{})
	must(clip.TrySetFieldByName("Name", "Lift"))
	must(clip.TrySetFieldByName("Clip", item.Id()))
	m.ClearSelection()
	m.SelectEntity(e)
	id := m.Snapshot().Id
	checkSpeed := func(want float64) {
		b := m.List()[0].DataBindingsByKey(player.PlayerBindingKey())
		if len(b) != 1 || b[0].FieldValueByName("Speed") != want {
			must(fmt.Errorf("expected Animation Player speed %g", want))
		}
	}
	submit := func(text string) {
		list, ok := details.GetElementById("boundEntityDataList")
		if ok {
			for _, entry := range list.Children {
				if entry.Children[0].Attribute("title") != player.PlayerBindingKey() {
					continue
				}
				for _, row := range entry.Children[1].Children {
					if row.Children[0].InnerLabel().Text() != "Speed" {
						continue
					}
					input := row.Children[1].Children[0].UI
					input.ToInput().SetTextWithoutEvent(text)
					input.ExecuteEvent(ui.EventTypeChange)
					return
				}
			}
		}
		must(fmt.Errorf("missing Speed input in Animation Player inspector"))
	}
	reopen := func(speed float64) {
		must(m.SaveStage(ed.Cache(), fs))
		m.ClearSelection()
		must(m.LoadStage(id, host, ed.Cache(), ed.Project()))
		m.SelectEntity(m.List()[0])
		checkSpeed(speed)
		cc, err := ed.Cache().Read(id)
		must(err)
		raw, err := fs.ReadFile(cc.ContentPath())
		must(err)
		stage, err := stages.Deserialize(raw)
		must(err)
		data, err := fs.ReadFile(item.ContentPath())
		must(err)
		h := engine.NewHost("stage-animation", nil, assets.NewMockDB(map[string][]byte{item.Id(): data}))
		lift := stage.Load(h).Roots[0]
		h.AdvanceSimulation(.25)
		y := lift.Transform.LocalPosition()[1]
		if y != matrix.Float(speed) {
			must(fmt.Errorf("at speed %g after .25s lift reached %g", speed, y))
		}
		slog.Info("Stage Animation Player reopened", "speed", speed, "seconds", .25, "y", y)
	}
	host.RunAfterFrames(10, func() {
		checkSpeed(1)
		submit("2")
		checkSpeed(2)
		ed.History().Undo()
		checkSpeed(1)
		ed.History().Redo()
		checkSpeed(2)
		reopen(2)
	})
	host.RunAfterFrames(22, func() {
		submit("1")
		checkSpeed(1)
		reopen(1)
		ed.cleanup()
		os.Exit(0)
	})
}
