package automation

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/automation/mcp"
)

type captureFixture struct {
	*Offline
	workspace string
}

func (*captureFixture) Capture(context.Context, Args) (mcp.Result, error) {
	panic("discovery should not perform a capture")
}

func (f *captureFixture) Invoke(_ context.Context, name string, _ Args) (any, error) {
	if name != "editor.state" {
		panic("unexpected editor action " + name)
	}
	return Args{"workspace": f.workspace, "previewReady": true, "viewportReady": f.workspace == "stage"}, nil
}

func TestCaptureTargetDiscovery(t *testing.T) {
	offline, h := testSession()
	run(t, h, `local t=kaiju.capture.targets()
 assert(t.geometry.ready and t.viewport.ready and not t.studio.ready)
 assert(t.editor==nil and t.playtest==nil and t.terrain==nil and not kaiju.supports("terrain.capture"))
 assert(kaiju.editor.state==nil)`)
	r, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"capture.targets","params":{"target":"studio"}}`))
	if err != nil {
		t.Fatal(err)
	}
	target := r.Data.(Args)["result"].(Args)
	if !slices.Contains(target["fields"].([]string), "width") {
		t.Fatal(target)
	}
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"capture.targets","params":{"target":"editor"}}`)); err == nil {
		t.Fatal("offline editor capture advertised")
	}
	live := &captureFixture{offline, "stage"}
	editor := Session("editor", live, Permissions{Save: true, Build: true, Launch: true}).Handler()
	for _, handler := range []mcp.Handler{editor, h} {
		run(t, handler, `assert(kaiju.capture.targets().studio.types.states=="array")
 local sheet=kaiju.capture.targets().studio.responseSheet
 assert(sheet.types.width and sheet.types.height and sheet.types.path and sheet.required[1]=="states")
 for _,target in pairs(kaiju.capture.targets()) do
 for _,key in ipairs(target.fields) do assert(target.types[key] and target.types[key]~="", key) end
 end`)
	}
	if (&batch{workspace: &workspace{live: true, p: Permissions{Save: true, Build: true, Launch: true}}}).captureTargets(Args{"playtestAllowed": false})["playtest"].(Args)["ready"] != false {
		t.Fatal("playtest target remained available after grant revocation")
	}
	run(t, editor, `local s=kaiju.editor.state()
 assert(s.workspace=="stage" and s.captures.viewport.ready and s.captures.playtest.ready)
 assert(s.captures.playtest.types.checkpoints=="array" and s.captures.playtest.types.against=="string")
 assert(s.captures.studio.ready==false and s.captures.geometry==nil)
 assert(s.captures.camera_preview.ready==false and not s.captures.terrain.ready)`)
	live.workspace = "mesh-terrain"
	run(t, editor, `local t=kaiju.capture.targets{target="terrain"}
 assert(kaiju.supports("terrain.capture") and t.ready and t.workspaces[1]=="mesh-terrain")
 assert(t.types.settle=="integer" and #t.fields==2 and not t.types.width)`)
	live.workspace = "material"
	run(t, editor, `local t=kaiju.capture.targets()
 assert(t.studio.ready and not t.viewport.ready)
 for _,field in ipairs(t.studio.fields) do assert(field~="width" and field~="height") end`)
	if live.workspace != "material" {
		t.Fatal("discovery switched workspace")
	}
}
