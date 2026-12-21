package automation

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestNavigationStageAutomation(t *testing.T) {
	script, err := os.ReadFile("../../../docs/examples/automation/navigation_stage.lua")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			offline, _ := testSession()
			session := Session(mode, offline, Permissions{})
			h := session.Handler()
			result := run(t, h, string(script))
			gate := result.Data.(Args)["value"].(Args)["gate"].(string)
			if len(offline.undo) != 1 {
				t.Fatal("expected one Stage history edit")
			}
			if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"navigation.bake_stage"}`)); err == nil {
				t.Fatal("bake_stage through inspect")
			}
			info, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"navigation.probe_stage","params":{"start":[12,0,2],"goal":[20,0,2]}}`))
			if err != nil || fmt.Sprint(info.Data.(Args)["result"].(Args)["status"]) != "blocked" {
				t.Fatal(info, err)
			}
			run(t, h, `
    local n, s = kaiju.navigation,kaiju.stage.current()
    local path = {start={12,0,2},goal={20,0,2}}
    assert(n.summary().stage=="stage")
    assert(n.probe(path).status=="ready")
    assert(n.silhouette{id="`+gate+`"}.enabled==false)
    local door = s:get("Door")
    local gate = s:get("Gate")
    gate.components={NavigationSilhouette={Owner=door.id,Disabled=true}}
    assert(n.probe_stage(path).status=="ready")
    local status=n.bake_stage{sectors={{x=0,z=0}}}
    assert(status.streaming)
    n.stream{sectors={{x=0,z=0},{x=1,z=0}}}
    assert(n.probe(path).status=="ready")
    n.set_silhouette{id=door.id,enabled=true}
    assert(n.probe(path).status=="blocked")
    assert(n.probe_stage(path).status=="ready")
   `)
		})
	}
}

func TestNavigationDeleteOwnerSubtree(t *testing.T) {
	_, h := testSession()
	run(t, h, `
    local s=kaiju.stage.current()
    s:create("NavigationSettings")
    s:create("cube",{position={3,-.5,2},scale={6,1,4},components={NavigationSurface={}}})
    local group=s:create("entity",{name="Group"})
    local door=s:create("entity",{parent=group.id})
    s:create("NavigationSilhouette",{name="Gate",position={3,.5,2},scale={.5,2,6},fields={Owner=door.id}})
    s:create("NavigationSilhouette",{name="Other",fields={Owner=door.id},locked=true})
  `)
	if _, err := h(t.Context(), "execute", json.RawMessage(`{"script":"kaiju.stage.current():get('Group'):delete()"}`)); err == nil {
		t.Fatal("deleted the owner of a locked silhouette")
	}
	run(t, h, `
    local n,s=kaiju.navigation,kaiju.stage.current()
    local gate=s:get("Gate")
    assert(n.stage().silhouettes[gate.id].owner~="")
    s:get("Other").locked=false
    s:get("Group"):delete()
    assert(n.stage().silhouettes[gate.id].owner=="")
    assert(n.probe_stage{start={1,0,2},goal={5,0,2}}.status=="blocked")
  `)
}

func TestNavigationStageRoundTrip(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	script, err := os.ReadFile("../../../docs/examples/automation/navigation_stage.lua")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(Args{"script": string(script), "params": Args{"save": true}})
	if _, err := h(t.Context(), "execute", raw); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []string{
		`assert(n.probe_stage(path).status=="blocked")
   s:get("Gate").components={NavigationSilhouette={Disabled=true,Owner=door.id}}
   s:get("Walker profile").components={NavigationProfile={Speed=4}}
   assert(n.stage().cache=="stale")
   s:save()`,
		`assert(n.probe_stage(path).status=="ready")
   assert(n.stage().profiles[1].speed==4)
   s:get("Gate").components={NavigationSilhouette={Disabled=false,Owner=door.id}}
   s:get("Walker profile").components={NavigationProfile={Speed=2}}
   s:save()`,
		`assert(n.probe_stage(path).status=="blocked")
   assert(n.stage().profiles[1].speed==2)`,
	} {
		d, err := authoring.Open(root, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		run(t, Session("headless", &Offline{Current: d}, Permissions{Save: true}).Handler(), `
    local s,n=kaiju.stage.current(),kaiju.navigation
    local door=s:get("Door")
    local path={start={12,0,2},goal={20,0,2}}
    assert(n.stage().cache=="current",n.stage().cache)
    assert(n.stage().silhouettes[s:get("Gate").id].owner==door.id)
  `+edit)
	}
}

func TestNavigationLinkAutomation(t *testing.T) {
	_, h := testSession()
	run(t, h, `
  local n,s=kaiju.navigation,kaiju.stage.current()
  local a,b={4,0,2},{10,0,2}
  local path={start={2,0,2},goal={12,0,2}}
  n.bake{floor={0,0,15,5,0},cuts={{center={7,.5,2},half={2,1,4}}},links={{start=a,["end"]=b,radius=.5,bidirectional=true}}}
  assert(#n.probe(path).links==1)
  s:create("NavigationSettings")
  s:create("cube",{position={2.5,-.5,2.5},scale={5,1,5},components={NavigationSurface={Role="walkable"}}})
  s:create("cube",{position={11.5,-.5,2.5},scale={5,1,5},components={NavigationSurface={Role="walkable"}}})
  local target=s:create("entity",{position=b})
  s:create("NavigationLink",{position=a,fields={Target=target.id,Bidirectional=false}})
  assert(#n.probe_stage(path).links==1)
  assert(n.probe_stage{start=path.goal,goal=path.start}.status~="ready")
  n.bake_stage()
  local baked=n.bake_path{stops={{id="a",position={1,0,2}},{id="b",position={3,0,2}}}}
  assert(#baked.path.legs==1 and #baked.sectors==0)
 `)
}
