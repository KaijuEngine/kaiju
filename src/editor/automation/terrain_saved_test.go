package automation

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	newRidge   = `local t=kaiju.terrain; local d=t.create{name="Ridge",columns=4,rows=4};`
	openRidge  = `local t=kaiju.terrain; local d=t.open{path="database/terrain/Ridge.terrain.json"};`
	buildRidge = `t.compile{revision=d.revision}`
	placeRidge = `t.place{revision=d.revision}`
)

func TestHLODProfileCompileAndPlace(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local t=kaiju.terrain
local d=t.create{name="Ridge",width=16,depth=16,columns=32,rows=32}
d=t.patch{revision=d.revision,edits={{op="settings",gridSize=8,hlodDistance=20,hlodCellSize=20,hlodEdgeLength=2}}}
t.save{revision=d.revision}`)
	r := run(t, h, openRidge+buildRidge)
	data, err := json.Marshal(r.Data)
	if err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Action struct {
			HLODAssets []string `json:"hlodAssets"`
			Sections   int      `json:"sections"`
		} `json:"action"`
	}
	if err = json.Unmarshal(data, &reply); err != nil || len(reply.Action.HLODAssets) != 1 || reply.Action.Sections != 4 {
		t.Fatalf("unexpected HLOD compilation response %s (%v)", data, err)
	}
	id, _ := json.Marshal(reply.Action.HLODAssets[0])
	run(t, h, openRidge+`
assert(d.hlodDistance==20 and d.hlodCellSize==20 and d.hlodEdgeLength==2)
local result=t.place{revision=d.revision}
assert(result.sections==4 and #result.hlodAssets==1 and result.hlodAssets[1]==`+string(id)+`)`)
}

func TestTerrainPublishRequiresSavedSource(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, newRidge+`t.save{revision=d.revision}`)
	run(t, h, openRidge+buildRidge)

	// Both cases can resolve an existing compiled mesh. A new terrain would
	// have no editable source and collision-only edits leave the mesh unchanged.
	const edited = openRidge + `d=t.patch{revision=d.revision,edits={{op="settings",collision=true}}};`
	for _, draft := range []string{newRidge, edited} {
		for _, action := range []string{buildRidge, placeRidge} {
			raw, _ := json.Marshal(Args{"script": draft + action})
			if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), "save the current Mesh Terrain") {
				t.Fatalf("unsaved terrain accepted by %s or wrong error: %v", action, err)
			}
		}
	}
	if len(o.Current.Stage.Entities) != 0 {
		t.Fatal("unsaved terrain changed the Stage")
	}
	// An unrelated private edit after placement must not change what is
	// validated at commit. Placement itself does not require save permission.
	run(t, Session("headless", o, Permissions{}).Handler(), openRidge+placeRidge+`;
		t.patch{revision=d.revision,edits={{op="settings",collision=true}}}`)
	if len(o.Current.Stage.Entities) != 1 {
		t.Fatal("could not place saved terrain")
	}
}

func TestTerrainPublishRejectsStaleSourceAtCommit(t *testing.T) {
	for _, action := range []string{"terrain.compile", "terrain.place", "history.accept"} {
		t.Run(action, func(t *testing.T) {
			_, o := contentProject(t)
			s := Session("headless", o, Permissions{Save: true})
			h := s.Handler()
			run(t, h, newRidge+`t.save{revision=d.revision}`)
			if action != "terrain.compile" {
				run(t, h, openRidge+buildRidge)
			}
			const path = "database/terrain/Ridge.terrain.json"
			b := s.Begin(t.Context())
			if action == "history.accept" {
				run(t, h, `kaiju.history.preview("Ridge");kaiju.stage.current():create("cube",{name="Marker"});`+openRidge+placeRidge)
				if _, err := b.Call(action, Args{"name": "Ridge"}); err != nil {
					t.Fatal(err)
				}
			} else {
				d, err := b.Call("terrain.open", Args{"path": path})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := b.Call(action, Args{"revision": d.(Args)["revision"]}); err != nil {
					t.Fatal(err)
				}
			}
			root := o.Current.Files.Root
			data, err := root.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := root.WriteFile(path, append(data, ' '), 0644); err != nil {
				t.Fatal(err)
			}
			if err := b.Commit(); err == nil || !strings.Contains(err.Error(), "changed on disk") {
				t.Fatalf("stale publish accepted or wrong error: %v", err)
			}
			if len(o.Current.Stage.Entities) != 0 {
				t.Fatal("stale terrain changed the Stage")
			}
			if action == "history.accept" {
				run(t, h, `local v=kaiju.history.list()[1]; kaiju.history.accept("Ridge",{v.changes.added[1]},v.version)`)
				if entities := o.Current.Stage.Entities; len(entities) != 1 || entities[0].Name != "Marker" {
					t.Fatal("could not accept unrelated entity from a variation")
				}
			}
		})
	}
}
