package automation

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/engine/systems/animation"
)

// Model the live editor's optional autoKey. A handoff may occur between
// reading the draft and committing a script, so omission matters.
type animationHandoffEditor struct {
	*animationEditor
	override bool
}

func (e *animationHandoffEditor) Invoke(ctx context.Context, name string, a Args) (any, error) {
	if name == "editor.state" {
		return Args{"workspace": "animation"}, nil
	}
	if name != "animation.preview" {
		return e.animationEditor.Invoke(ctx, name, a)
	}
	_, e.override = a["autoKey"]
	if !e.override {
		a["autoKey"] = e.snapshot["autoKey"]
	}
	result, err := e.animationEditor.Invoke(ctx, name, a)
	if err == nil {
		e.snapshot["revision"] = "live"
	}
	return result, err
}

func (*animationHandoffEditor) Capture(context.Context, Args) (mcp.Result, error) {
	panic("animation capture must use a detached Stage")
}

func TestAnimationLiveAutoKeyHandoff(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local s=kaiju.stage.current()
 s:create("cube",{name="Base"})
 s:create("cube",{name="Lid"})`)
	run(t, h, `local a=kaiju.animation
 a.new{name="Open",duration=1}
 a.save{path="Content/Open.kanim"}`)
	asset, err := o.Current.OpenAnimation("Content/Open.kanim", "")
	if err != nil {
		t.Fatal(err)
	}
	owner := o.Current.Stage.Entities[0].Id
	lid := o.Current.Stage.Entities[1].Id
	editor := &animationHandoffEditor{animationEditor: &animationEditor{o, Args{"asset": asset, "owner": owner, "links": map[string]string{"lid": lid}, "revision": "live", "autoKey": true}, ""}}
	live := Session("editor", editor, Permissions{}).Handler()
	run(t, live, `local a=kaiju.animation
 local d=a.new{name="New",owner="Base",duration=1,tracks={{target="lid",property="position",axis="x",keys={{time=0,value=1}}}}}
 local id=kaiju.stage.current():get("Lid").id
 assert(d.autoKey and d.links.lid==id and a.current().autoKey)
 local p=a.preview{}
 assert(p.autoKey and p.links.lid==id)`)
	if editor.override {
		t.Fatal("new draft overwrote the editor's toggle")
	}
	run(t, live, `local a=kaiju.animation assert(a.current().autoKey) assert(a.open{path="Content/Open.kanim"}.autoKey) assert(a.preview{}.autoKey)`)
	if editor.override {
		t.Fatal("opened draft overwrote the editor's toggle")
	}
	editor.revision = "live"
	run(t, live, `kaiju.animation.preview{autoKey=false}`)
	if !editor.override || editor.snapshot["autoKey"] != false {
		t.Fatal("explicit autoKey=false ignored")
	}
	editor.revision = ""
	run(t, live, `local a=kaiju.animation a.new{name="Next",duration=1} assert(not a.preview{}.autoKey)`)
	if editor.override {
		t.Fatal("implicit autoKey changed false")
	}
	run(t, live, `local a=kaiju.animation a.open{path="Content/Open.kanim"} assert(a.preview{autoKey=true}.autoKey)`)
	if !editor.override || editor.snapshot["autoKey"] != true {
		t.Fatal("explicit autoKey=true ignored")
	}
}

func TestAnimationPartialBinding(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local s=kaiju.stage.current()
 s:create("cube",{name="Player"})
 s:create("cube",{name="Lid"})`)
	result := run(t, h, `local a=kaiju.animation
 local d=a.new{name="Open",duration=1,owner="Player",tracks={
  {target="lid",property="position",axis="x",keys={{time=0,value=0}}},
  {target="light",property="position",axis="y",keys={{time=0,value=0}}},
  {target="light",property="position",axis="z",keys={{time=0,value=0}}}},
  cues={{target="bell",component="Bell",event="Chime",time=0.5}}}
 assert(table.concat(d.missingTargets,",")=="bell,lid,light")
 local p=a.preview{links={lid=kaiju.stage.current():get("Lid").id},allowPartial=true}
 assert(table.concat(p.missingTargets,",")=="bell,light")`)
	if names, ok := result.Data.(Args)["missingTargets"].([]string); !ok || strings.Join(names, ",") != "bell,light" {
		t.Fatal("partial publish should report missing slots", result.Data)
	}
	rejectAnimation(t, h, `kaiju.animation.preview{}`, "unbound target")
	rejectAnimation(t, h, `kaiju.animation.preview{allowPartial=true,links={lid="nowhere"}}`, "not found")
	rejectAnimation(t, h, `kaiju.animation.preview{allowPartial=true,target="light"}`, "unbound preview")
	rejectAnimation(t, h, `kaiju.animation.preview{allowPartial=true,owner="nowhere"}`, "not found")
	rejectAnimation(t, h, `kaiju.animation.save{path="Content/Bad.kanim"}`, "permission")
	run(t, h, `local a=kaiju.animation local c=a.current()
 assert(c.links.lid==kaiju.stage.current():get("Lid").id)
 local p=a.patch{revision=c.revision,operations={
 {op="state",track=1,state={muted=true}},{op="state",track=2,state={muted=true}}}}
 assert(table.concat(p.missingTargets,",")=="bell")
 assert(table.concat(a.current().missingTargets,",")=="bell")
 a.preview{}`)
	rejectAnimation(t, h, `local a=kaiju.animation a.undo{revision=a.current().revision}`, "unbound target")
	run(t, h, `local a=kaiju.animation local c=a.current()
 assert(c.states[2].muted)
 local p=a.undo{revision=c.revision,allowPartial=true}
 assert(table.concat(p.missingTargets,",")=="bell,light")`)
	if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"animation","width":1}`)); err == nil || !strings.Contains(err.Error(), "unbound target") {
		t.Fatalf("render should require bindings: %v", err)
	}
	run(t, h, `local a=kaiju.animation local p=a.redo{revision=a.current().revision,allowPartial=true}
 assert(table.concat(p.missingTargets,",")=="bell" and p.links.lid)`)
	run(t, h, `local a=kaiju.animation
 local p=a.preview{links={},allowPartial=true}
 assert(table.concat(p.missingTargets,",")=="bell,lid")`)
}

func TestAnimationSharedCapture(t *testing.T) {
	vulkan := os.Getenv("KAIJU_TEST_VULKAN") == "1"
	if vulkan {
		studioSDK(t)
	}
	_, o := contentProject(t)
	run(t, Session("headless", o, Permissions{}).Handler(), `kaiju.stage.current():create("cube",{name="Base"})`)
	model := func(name string, x float64) *animationdoc.Document {
		v, err := animationdoc.NewDraft(animation.Clip{Name: name, Duration: 1, Tracks: []animation.Track{{Property: "position", Axis: "x", Keys: []animation.Key{{Value: x}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	base, artist := model("Base", 0), model("Artist", 1)
	for _, name := range []string{"OnlyArtist", "Both"} {
		if err := base.Variants.Keep(name, artist); err != nil {
			t.Fatal(err)
		}
	}
	ed := &animationHandoffEditor{animationEditor: &animationEditor{o, Args{"asset": authoring.AnimationAsset{Model: base}, "owner": o.Current.Stage.Entities[0].Id, "revision": "live"}, "live"}}
	h := Session("editor", ed, Permissions{}).Handler()
	run(t, h, `local a=kaiju.animation local c=a.current()
 local cap=kaiju.capture.targets{target="animation"}
 assert(cap.types.shared=="boolean" and cap.types.againstShared=="boolean")
 a.variation{name="Both",revision=c.revision}`)
	// Width fails after the gallery and revision checks but before rendering.
	for _, tc := range []struct {
		opts Args
		want string
	}{
		{Args{"variation": "OnlyArtist", "revision": artist.Revision()}, "64..4096"},
		{Args{"variation": "OnlyArtist", "shared": false}, "unknown animation variation"},
		{Args{"variation": "Both", "revision": base.Revision()}, "64..4096"},
		{Args{"variation": "Both", "shared": true, "revision": artist.Revision()}, "64..4096"},
		{Args{"variation": "Both", "shared": true, "revision": base.Revision()}, "changed"},
		{Args{"variation": "OnlyArtist", "against": "OnlyArtist", "times": []float64{0}}, "64 pixels"},
		{Args{"against": "OnlyArtist", "againstShared": false, "times": []float64{0}}, "unknown animation variation"},
		{Args{"againstShared": true}, "requires against"},
		{Args{"shared": true}, "requires variation"},
	} {
		tc.opts["target"], tc.opts["width"] = "animation", 1
		raw, _ := json.Marshal(tc.opts)
		if _, err := h(t.Context(), "capture", raw); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s expected %s, got %v", raw, tc.want, err)
		}
	}
	if vulkan {
		r, err := h(t.Context(), "capture", json.RawMessage(`{"target":"animation","times":[0,1],"width":384,"height":384,"variation":"Both","shared":false,"against":"Both","againstShared":true}`))
		if err != nil {
			t.Fatal(err)
		}
		meta := r.Data.(Args)
		if len(r.PNG) == 0 || meta["shared"] != false || meta["againstShared"] != true || meta["revision"] != base.Revision() || meta["candidateRevision"] != artist.Revision() {
			t.Fatal(meta)
		}
	}
}
