package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"kaijuengine.com/rendering"
)

func TestViewportSession(t *testing.T) {
	o, h := testSession()
	before := o.Current
	run(t, h, `assert(kaiju.supports('viewport.display') and not kaiju.supports('viewport'))
local v = kaiju.viewport
local editing = v.display()
assert(editing.effective.viewDistance==10000)
assert(v.configure{viewDistance=1350}.effective.viewDistance==1350)
assert(editing.configured.grid.visible and editing.effective.environment.fog)
assert(editing.effective.environment.cameraEffects and editing.effective.environment.cameraPasses==false)
assert(editing.effective.environment.fullQuality==false)
assert(v.configure{environment={fullQuality=true}}.configured.environment.fullQuality)
assert(v.configure{environment={cameraPasses=true}}.effective.environment.cameraPasses)
assert(v.preset("editing").effective.environment.cameraPasses==false)
assert(v.display().configured.viewDistance==1350)
assert(v.preset("production").effective.environment.cameraPasses)
local m = editing.effective.markers
assert(m.enabled and m.lights and m.cameras and m.effects and m.size==24 and m.occlusion=="ghost")
v.preset("modeling")
v.configure{markers={size=32,occlusion="visible",lights=false,audio=false}}
local changed = v.configure{markers={effects=false}}.effective.markers
assert(changed.size==32 and changed.occlusion=="visible" and changed.cameras and not changed.lights and not changed.effects)
v.configure{grid={visible=false,majorDivisions=8,contrast="custom",color=vec3(.25,.5,.75)},environment={brightness=.25},helpers=false}
local x = v.configure{grid={scale="fixed",spacing=2}}
assert(x.configured.grid.color[3]==.75 and x.effective.grid.majorDivisions==8)
assert(x.configured.environment.background=="neutral" and x.effective.environment.brightness==.25)`)
	if o.Current != before || len(o.undo) != 0 {
		t.Fatal("viewport change entered stage history")
	}
	report, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"viewport.display"}`))
	if err != nil {
		t.Fatal(err)
	}
	d := report.Data.(Args)["result"].(Args)["configured"].(rendering.ViewportDisplay)
	if d.Grid.Visible || d.Helpers || d.Grid.Spacing != 2 || d.Markers.Lights || d.Markers.Audio || d.Markers.Size != 32 {
		t.Fatal("inspect lost session display")
	}
	for _, script := range []string{
		`kaiju.viewport.configure{viewDistance=0}`, `kaiju.viewport.configure{viewDistance=10001}`,
		`kaiju.viewport.configure{viewDistance="near"}`,
		`kaiju.viewport.configure{grid={opacity=-.1}}`, `kaiju.viewport.configure{grid={thickness=4}}`,
		`kaiju.viewport.configure{grid={unknown=true}}`, `kaiju.viewport.configure{environment={color={1,2}}}`,
		`kaiju.viewport.configure{helpers=1}`, `kaiju.viewport.configure{environment={brightness=3}}`,
		`kaiju.viewport.configure{environment={cameraPasses=1}}`,
		`kaiju.viewport.configure{environment={fullQuality=1}}`,
		`kaiju.viewport.configure{markers={enabled=1}}`, `kaiju.viewport.configure{markers={camera=true}}`,
		`kaiju.viewport.configure{markers={size=11}}`, `kaiju.viewport.configure{markers={size=97}}`,
		`kaiju.viewport.configure{markers={occlusion="bad"}}`, `kaiju.viewport.configure{markers=false}`,
		`kaiju.viewport.preset("bad")`, `kaiju.viewport.reset();error("rollback")`,
	} {
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatalf("accepted %s", script)
		}
	}
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"viewport.reset"}`)); err == nil {
		t.Fatal("inspect accepted a mutation")
	}
	run(t, h, `local v=kaiju.viewport
assert(v.display().configured.grid.spacing==2 and v.display().configured.markers.size==32)
local p=v.preset("production")
assert(not p.effective.grid.visible and not p.configured.helpers and p.effective.environment.fog)
assert(v.reset().configured.grid.visible)`)
	run(t, h, `kaiju.stage.current():create('cube'); kaiju.viewport.preset("modeling")`)
	run(t, Session("headless", o, Permissions{}).Handler(), `assert(kaiju.viewport.display().effective.environment.background=="sky")`)
}

type liveDisplay struct {
	*Offline
	state   ViewportState
	commits int
}

func (l *liveDisplay) Invoke(_ context.Context, name string, args Args) (any, error) {
	switch name {
	case "viewport.pick_all":
		if fmt.Sprint(args["x"], ",", args["y"]) != "12,34" {
			return nil, fmt.Errorf("picking target not ready")
		}
		return []Args{{"name": "front", "id": "a"}, {"name": "back", "id": "b"}}, nil
	case "viewport.display":
		return l.state, nil
	case "viewport.configure":
		if args["before"] != l.state {
			return nil, fmt.Errorf("stale display")
		}
		l.state.Configured = args["display"].(rendering.ViewportDisplay)
		l.commits++
		return true, nil
	}
	return nil, fmt.Errorf("unexpected operation %s", name)
}

func TestViewportLiveSession(t *testing.T) {
	o, _ := testSession()
	d := rendering.DefaultViewportDisplay()
	l := &liveDisplay{Offline: o, state: ViewportState{Configured: d, Saved: d, Lighting: true}}
	l.state.Saved.Grid.Spacing = 7
	l.state.Saved.ViewDistance = 600
	l.state.Saved.Markers.Size = 40
	h := Session("editor", l, Permissions{}).Handler()
	run(t, h, `local v=kaiju.viewport
v.preset("modeling")
local x=v.configure{viewDistance=2500,grid={axes=false},markers={occlusion="occluded",cameras=false}}
assert(x.effective.viewDistance==2500)
assert(x.lighting and not x.effective.grid.axes)
assert(x.effective.markers.occlusion=="occluded" and not x.effective.markers.cameras)
assert(x.effective.environment.fog and x.effective.environment.background=="sky")
assert(x.effective.environment.cameraPasses and x.configured.environment.cameraPasses==false)
assert(not x.configured.environment.fog and x.configured.environment.background=="neutral")`)
	if l.commits != 1 || l.state.Saved.Grid.Spacing != 7 {
		t.Fatal("expected one session edit and unchanged artist preferences")
	}
	l.state.Lighting = false
	run(t, h, `assert(kaiju.viewport.display().effective.environment.background=="neutral")`)
	for _, script := range []string{`kaiju.viewport.reset();error("abort")`, `kaiju.viewport.reset();kaiju.stage.current():create('cube')`} {
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || l.commits != 1 || len(o.undo) != 0 {
			t.Fatal("unexpected partial edit")
		}
	}
	run(t, h, `local d=kaiju.viewport.reset().effective
assert(d.viewDistance==600 and d.grid.spacing==7 and d.markers.size==40 and d.markers.cameras)`)
	if l.state.Configured != l.state.Saved {
		t.Fatal("reset failed to restore saved preferences")
	}
}

func TestViewportCaptureIsolation(t *testing.T) {
	w := workspace{display: rendering.DefaultViewportDisplay()}
	if d := w.captureDisplay(Args{"target": "viewport"}); d == nil || *d != w.display {
		t.Fatal("missing viewport settings")
	}
	if w.captureDisplay(Args{"target": "production", "display": w.display}) != nil {
		t.Fatal("working aids leaked into production")
	}
}

func TestViewportPickAllSession(t *testing.T) {
	o, offline := testSession()
	run(t, offline, `assert(not kaiju.supports("viewport.pick_all"))`)
	live := Session("editor", &liveDisplay{Offline: o}, Permissions{}).Handler()
	run(t, live, `local hits=kaiju.viewport.pick_all(12,34)
        assert(#hits==2 and hits[1].id=="a" and hits[2].name=="back")`)
	if _, err := live(t.Context(), "inspect", json.RawMessage(`{"query":"viewport.pick_all","params":{"x":12,"y":34}}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := live(t.Context(), "inspect", json.RawMessage(`{"query":"viewport.pick_all"}`)); err == nil {
		t.Fatal("expected unavailable target error")
	}
	if len(o.undo) != 0 {
		t.Fatal("picking must not edit the Stage")
	}
}
