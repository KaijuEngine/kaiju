// Copyright (c) 2026 Brent Farris. MIT License.
package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	ms "kaijuengine.com/editor/authoring/materialstudio"
)

const responseDraft = `local m=kaiju.material
m.create{preset="magic"}
m.response{preset="charge"}
m.response{response={id="alarm",type="bool",tracks={{parameter="layer.rim.power",keys={
 {position=0,value={2}},{position=1,mode="step",value={7}}
}}}}}
`

func TestResponseStatesSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o, _ := testSession()
			h := Session(mode, o, Permissions{}).Handler()
			run(t, h, responseDraft+`
local rev=m.inspect{}.revision
local r=m.response_states{revision=rev,states={
 {name="Authored"},
 {name="Both",inputs={charge=2,alarm=1}},
 {name="Half",inputs={charge=.5}}
}}
assert(r.revision==rev and m.inspect{}.revision==rev)
assert(#r.states==3 and r.states[1].name=="Authored")
assert(r.states[2].normalized.charge==1 and r.states[2].inputs.charge==2)
assert(r.states[2].parameters["layer.rim.power"][1]==7)
assert(r.states[2].parameters["layer.rim.intensity"][1]==5)
assert(r.states[3].normalized.charge==.5 and r.states[3].parameters["layer.rim.power"]==nil)
assert(r.states[3].parameters["layer.rim.intensity"][1]<5)
`)
			for _, tc := range []struct{ args, want string }{
				{`states={{name="A"},{name="A"}}`, "unique name"},
				{`states={{name="A",inputs={oops=1}}}`, "missing response"},
				{`states={{name="A",inputs={alarm=.5}}}`, "invalid bool"},
				{`states={{name="A",inputs={charge="bad"}}}`, "numeric input"},
				{`states={{name="A",input="charge"}}`, "unknown field"},
				{`states={{name="A"}},revision="stale"`, "revision changed"},
			} {
				studioMustFail(t, h, responseDraft+`m.response_states{`+tc.args+`}`, tc.want)
			}
		})
	}
}

// A state sheet on the editor connection uses the isolated worker. Calling
// the live viewport or changing the active audition would disrupt the artist.
type responseEditor struct {
	*Offline
	state ms.State
}

func (e *responseEditor) Invoke(_ context.Context, name string, _ Args) (any, error) {
	if name != "material.current" {
		return nil, fmt.Errorf("unexpected command %s", name)
	}
	return Args{"state": e.state, "mesh": "walking"}, nil
}
func (e *responseEditor) Capture(context.Context, Args) (mcp.Result, error) {
	return mcp.Result{}, fmt.Errorf("unexpected live capture")
}

func TestResponseStateSheet(t *testing.T) {
	o := studioMovingQuad(t)
	s, err := ms.FromPreset("magic")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ms.ResponsePreset(s, "charge")
	if err != nil {
		t.Fatal(err)
	}
	if err = ms.SetResponse(&s, r); err != nil {
		t.Fatal(err)
	}
	rev := ms.Revision(s)
	editor := &responseEditor{o, s}
	for _, mode := range []string{"editor", "headless"} {
		t.Run(mode, func(t *testing.T) {
			h := Session(mode, editor, Permissions{}).Handler()
			if mode == "headless" {
				run(t, h, `local m=kaiju.material
m.create{preset="magic"}
m.response{preset="charge"}
m.audition{input="charge",value=.7}
m.preview{mesh="walking"}`)
			}
			for _, tc := range []struct{ options, want string }{
				{`"states":[]`, "1..8"},
				{`"states":[{"name":"a"},{"name":"b","inputs":{"bad":3}}]`, "missing response"},
				{`"states":[{"name":"a","inputs":{"charge":null}}]`, "numeric input"},
				{`"states":[{"name":"a"}],"shots":[{}]`, "unexpected"},
				{`"states":[{"name":"a"}],"revision":"old"`, "revision changed"},
				{`"states":[{"name":"a"}],"mesh":"missing"`, "project mesh ID"},
			} {
				if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"studio",`+tc.options+`}`)); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("%s: %v", tc.options, err)
				}
			}
			if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
				return
			}
			studioSDK(t)
			result, err := h(t.Context(), "capture", json.RawMessage(`{"target":"studio","states":[{"name":"Idle","inputs":{"charge":0}},{"name":"Full","inputs":{"charge":1}},{"name":"Back","inputs":{"charge":0}}],"time":1,"width":384,"height":128,"columns":3,"pose":{"clip":"Walk","time":0}}`))
			if err != nil {
				t.Fatal(err)
			}
			cells := result.Data.(Args)["frames"].([]Args)
			if len(cells) != 3 || cells[1]["mesh"] != "walking" || cells[1]["state"].(ms.ResponseSample).Name != "Full" || cells[1]["rmse"].(float64) < .005 || cells[2]["rmse"].(float64) > .001 {
				t.Fatalf("unexpected sheet: %v", cells)
			}
			if ms.Revision(editor.state) != rev {
				t.Fatal("changed editor source")
			}
		})
	}
}
