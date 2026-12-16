//go:build editor && debug

package integration_testing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
)

func init() {
	tests["stage-import"] = func(host *engine.Host) { integrationTestStageImport(host, false) }
	tests["stage-import-cancel"] = func(host *engine.Host) { integrationTestStageImport(host, true) }
}

// Replay a saved Stage against an empty workspace without writing the project.
// Measure main-thread frame gaps as well as the synchronous transaction.
// Set KAIJU_IMPORT_PROJECT to a project with a saved default Stage and
// converted debug products, then run -integrationtest=stage-import or
// -integrationtest=stage-import-cancel (cancel halfway through placement).
func integrationTestStageImport(host *engine.Host, interrupt bool) {
	root := os.Getenv("KAIJU_IMPORT_PROJECT")
	if root == "" {
		panic("set KAIJU_IMPORT_PROJECT to the saved project directory")
	}
	doc, err := authoring.Open(root, "")
	if err != nil {
		panic(err)
	}
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = doc.Files
	// ReadSources indexes authoring files. The editor loads converted models.
	paths := map[string]string{}
	raw, err := doc.Files.ReadFile(".kaiju/debug/paths.json")
	if err != nil {
		panic(err)
	}
	if err = json.Unmarshal(raw, &paths); err != nil {
		panic(err)
	}
	contents := doc.Cache.List()
	for i, c := range contents {
		if p := paths[c.Id()]; filepath.IsLocal(p) && strings.HasPrefix(p, ".kaiju/") {
			contents[i].Product = p
		}
	}
	db.SetProjectContentIndex(contents)
	var stage stage_workspace.StageWorkspace
	if err := stage.Initialize(ed); err != nil {
		panic(err)
	}
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	m := ed.StageView().Manager()
	doc.Stage.Id = m.StageId()
	var total int
	var count func([]stages.EntityDescription)
	count = func(list []stages.EntityDescription) {
		total += len(list)
		for i := range list {
			count(list[i].Children)
		}
	}
	count(doc.Stage.Entities)
	if total == 0 || len(m.List()) != 0 {
		panic("expected a nonempty saved Stage and an empty test workspace")
	}
	ctx, cancel := context.WithCancel(context.Background())
	var spawned int
	m.OnEntitySpawn.Add(func(*editor_stage_manager.StageEntity) {
		spawned++
		if interrupt && spawned == (total+1)/2 {
			cancel()
		}
	})
	host.RunAfterFrames(12, func() {
		start := time.Now()
		last := start
		var gaps []time.Duration
		sample := func() {
			now := time.Now()
			gaps = append(gaps, now.Sub(last))
			last = now
		}
		models := editor_stage_manager.NewStageImport(m.Snapshot(), doc.Stage)
		var advance func()
		advance = func() {
			ready, err := models.Prepare(ctx, host)
			if ready && err == nil {
				ready, err = models.PrepareEntities(ctx, m, &ed.project)
			}
			if err != nil {
				panic(err)
			}
			if !ready {
				host.RunNextFrame(func() { sample(); advance() })
				return
			}
			applyStart := time.Now()
			ed.history.BeginTransaction()
			err = m.ApplyStageContext(ctx, &ed.project, doc.Stage, models)
			var draws <-chan struct{}
			want := total
			if interrupt {
				if !errors.Is(err, context.Canceled) || spawned != (total+1)/2 {
					panic(fmt.Sprintf("expected cancellation halfway through, spawned=%d err=%v", spawned, err))
				}
				ed.history.RollbackTransaction()
				want = 0
			} else {
				if err != nil {
					panic(err)
				}
				ed.history.CommitTransaction()
				draws = models.SubmitDraws(host)
			}
			apply := time.Since(applyStart)
			// Include UI clean and render frames after the last registration.
			settled := 0
			var tick func()
			tick = func() {
				sample()
				if time.Since(start) > time.Minute {
					panic("timed out waiting for the hierarchy and drawings")
				}
				select {
				case <-draws:
					draws = nil
				default:
				}
				if draws == nil && stage.HierarchyRowCount() == want {
					settled++
				} else {
					settled = 0
				}
				if settled < 6 {
					host.RunNextFrame(tick)
					return
				}
				if len(m.List()) != want || ed.history.IsInTransaction() || ed.history.HasPendingChanges() == interrupt {
					panic("inconsistent Stage or undo history after import")
				}
				slices.Sort(gaps)
				fmt.Printf("stage-import cancelled=%t spawned=%d entities=%d rows=%d apply=%s elapsed=%s frames=%d p95=%s max=%s\n",
					interrupt, spawned, len(m.List()), stage.HierarchyRowCount(), apply, last.Sub(start), len(gaps),
					gaps[(len(gaps)*95-1)/100], gaps[len(gaps)-1])
				cancel()
				ed.cleanup()
				doc.Close()
				os.Exit(0)
			}
			host.RunNextFrame(tick)
		}
		advance()
	})
}
