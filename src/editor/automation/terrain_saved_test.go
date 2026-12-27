package automation

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

const (
	newRidge   = `local t=kaiju.terrain; local d=t.create{name="Ridge",columns=4,rows=4};`
	openRidge  = `local t=kaiju.terrain; local d=t.open{path="Content/Terrains/Ridge.terrain"};`
	buildRidge = `t.compile{revision=d.revision}`
	placeRidge = `t.place{revision=d.revision}`
)

func TestHLODLevelsSaveEditReopen(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local t=kaiju.terrain
local d=t.create{name="Ridge",width=16,depth=16,columns=64,rows=64}
d=t.patch{revision=d.revision,edits={
 {op="settings",gridSize=4,hlodDistance=20,hlodCellSize=4,hlodEdgeLength=.45,streamDistance=150,
  hlodLevels={{distance=40,cellSize=8,edgeLength=.7},{distance=60,cellSize=12,edgeLength=1.1},{distance=80,cellSize=24,edgeLength=2}}},
 {op="profile",action="add",name="High"}}}
t.save{revision=d.revision}`)
	run(t, h, openRidge+`
assert(#d.hlodLevels==3 and d.profiles[1].hlodLevels[3].distance==80)
for _,bad in ipairs({{distance=35,cellSize=6},{distance=20,cellSize=10,edgeLength=1},{distance=150,cellSize=12,edgeLength=1},{distance=60,cellSize=20,edgeLength=1,unknown=1}}) do
 local ok=pcall(t.patch,{revision=d.revision,edits={{op="settings",hlodLevels={bad}}}})
 assert(not ok and t.inspect().revision==d.revision)
end
d=t.patch{revision=d.revision,edits={{op="settings",hlodLevels={{distance=45,cellSize=10,edgeLength=1.5}}}}}
t.save{revision=d.revision}`)
	run(t, h, openRidge+`
assert(#d.hlodLevels==1 and d.hlodLevels[1].distance==45 and d.hlodLevels[1].edgeLength==1.5)
assert(#d.profiles[1].hlodLevels==3 and d.profiles[1].hlodLevels[1].distance==40)
d=t.patch{revision=d.revision,edits={{op="settings",hlodLevels={}}}}
assert(#t.inspect().hlodLevels==0 and t.inspect().hlodDistance==20)
d=t.patch{revision=d.revision,edits={{op="profile",action="load",name="High"},{op="settings",hlodDistance=0}}}
assert(#t.inspect().hlodLevels==0 and t.inspect().hlodDistance==0)
d=t.patch{revision=d.revision,edits={{op="profile",action="load",name="High"}}}
t.save{revision=d.revision}`)
	run(t, h, openRidge+buildRidge)
	run(t, h, openRidge+`
assert(#d.hlodLevels==3 and d.hlodLevels[1].cellSize==8 and d.hlodLevels[3].distance==80)
local result=t.place{revision=d.revision}
assert(#result.hlodAssets==30 and #result.hlodAssetLevels==30)
assert(result.hlodAssetLevels[1]==1 and result.hlodAssetLevels[17]==2 and result.hlodAssetLevels[26]==3 and result.hlodAssetLevels[30]==4)`)
}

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
			HLODAssets      []string `json:"hlodAssets"`
			HLODAssetLevels []int    `json:"hlodAssetLevels"`
			Sections        int      `json:"sections"`
		} `json:"action"`
	}
	if err = json.Unmarshal(data, &reply); err != nil || len(reply.Action.HLODAssets) != 1 || len(reply.Action.HLODAssetLevels) != 1 || reply.Action.HLODAssetLevels[0] != 1 || reply.Action.Sections != 4 {
		t.Fatalf("unexpected HLOD compilation response %s (%v)", data, err)
	}
	id, _ := json.Marshal(reply.Action.HLODAssets[0])
	run(t, h, openRidge+`
assert(d.hlodDistance==20 and d.hlodCellSize==20 and d.hlodEdgeLength==2)
local result=t.place{revision=d.revision}
assert(result.sections==4 and #result.hlodAssets==1 and result.hlodAssets[1]==`+string(id)+`)`)
}

func TestTerrainAssetDrop(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, newRidge+`t.save{revision=d.revision}`)
	s := Session("headless", o, Permissions{})
	edit := s.Handler()
	const asset = `local t=kaiju.terrain; local id=kaiju.assets.list{kind="Terrain"}[1].id;`
	run(t, edit, asset+`assert(not pcall(t.place,{assetId=id,position={1,2,3}}))`)
	if len(o.Current.Stage.Entities) != 0 {
		t.Fatal("uncompiled terrain changed Stage")
	}
	run(t, h, openRidge+buildRidge)
	run(t, edit, asset+`
		local a=t.place{assetId=id,position=vec3(1,2,3)}
		local d=t.open{assetId=id}
		for _,bad in ipairs({
			{assetId=id}, {assetId=d.id,position={1,2,3}},
			{assetId=id,revision=d.revision,position={1,2,3}},
			{revision=d.revision,position={1,2}}, {assetId=id,position={1,2,3,4}}
		}) do assert(not pcall(t.place,bad)) end
		local b=t.place{revision=d.revision,position={4,5,6}}
		assert(a.root~=b.root and a.asset==b.asset)
		assert(t.place{revision=d.revision}.root==a.root)
		d=t.patch{revision=d.revision,edits={{op="settings",collision=true}}}
		assert(not pcall(t.place,{assetId=id,position={0,0,0}}))
	`)
	roots := o.Current.Stage.Entities
	if len(roots) != 2 || roots[0].Position != (matrix.Vec3{1, 2, 3}) || roots[1].Position != (matrix.Vec3{4, 5, 6}) {
		t.Fatal("refresh did not preserve the two terrain placements")
	}

	// Republish to restore a deleted section on the second placement.
	// Accepting just that child must still recheck the source at commit.
	child := roots[1].Children[0].Id
	roots[1].Children = nil
	run(t, edit, `kaiju.history.preview("Restore");`+openRidge+placeRidge)
	b := s.Begin(t.Context())
	if _, err := b.Call("history.accept", Args{"name": "Restore", "ids": []any{child}}); err != nil {
		t.Fatal(err)
	}
	run(t, h, openRidge+`
		d=t.patch{revision=d.revision,edits={{op="settings",collision=true}}}
		t.save{revision=d.revision}`)
	if err := b.Commit(); err == nil || !strings.Contains(err.Error(), "changed on disk") {
		t.Fatalf("accepted stale secondary terrain section or wrong error: %v", err)
	}
}

type editingTerrainAdapter struct {
	*Offline
	dirty string
}

func (a *editingTerrainAdapter) CheckTerrainDrop(_ context.Context, path string) error {
	if path == a.dirty {
		return errors.New("unsaved terrain")
	}
	return nil
}

func TestTerrainDropChecksWorkspaceAtCommit(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	saved := run(t, h, newRidge+`t.save{revision=d.revision}`).Data.(Args)["action"].(Args)
	run(t, h, openRidge+buildRidge)
	adapter := &editingTerrainAdapter{Offline: o}
	b := Session("headless", adapter, Permissions{}).Begin(t.Context())
	if _, err := b.Call("terrain.place", Args{"assetId": saved["assetId"], "position": matrix.Vec3Zero()}); err != nil {
		t.Fatal(err)
	}
	adapter.dirty = saved["path"].(string)
	if err := b.Commit(); err == nil || !strings.Contains(err.Error(), "unsaved terrain") || len(o.Current.Stage.Entities) != 0 {
		t.Fatalf("dropped a terrain with pending workspace changes or wrong error: %v", err)
	}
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
			const path = "Content/Terrains/Ridge.terrain"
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
