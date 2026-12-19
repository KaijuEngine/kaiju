package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/systems/animation"
)

func rejectAnimation(t *testing.T, h mcp.Handler, script, want string) {
	t.Helper()
	raw, _ := json.Marshal(Args{"script": script})
	if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q, got %v for %s", want, err, script)
	}
}

func TestAnimationKeyClipboard(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `
		local a=kaiju.animation
		assert(kaiju.describe("animation.paste").schema.classes.KaijuAnimationClipboard)
		local d=a.new{name="Original",duration=1,tracks={
		  {property="position",axis="x",keys={{time=0,value=1,out=3,interpolation="cubic"},{time=0.5,value=2}}}
		}}
		local c=a.copy{from=0,to=1,tracks={0}}
		assert(c.count==2 and c.span==0.5 and d.revision==c.revision)
		d=a.new{name="Destination",duration=1,fps=30}
		d=a.paste{revision=d.revision,clipboard=c.clipboard,frame=30}
		assert(d.time==1 and d.clip.duration==1.5 and d.clip.tracks[1].keys[1].out==3)
		a.preview{revision=d.revision}
	`)
	run(t, h, `
		local a=kaiju.animation
		local c=a.cut{revision=a.current().revision,from=1,to=1}
		assert(c.count==1 and #a.current().clip.tracks[1].keys==1)
		local d=a.paste{revision=c.revision,clipboard=c.clipboard,time=0.5}
		assert(d.clip.tracks[1].keys[1].time==0.5)
		a.preview{revision=d.revision}
	`)
	rejectAnimation(t, h, `kaiju.animation.cut{revision="stale",from=0,to=1}`, "revision changed")
	rejectAnimation(t, h, `kaiju.animation.cut{from=0,to=1}`, "revision")
	rejectAnimation(t, h, `kaiju.animation.copy{from=0}`, "to")
	rejectAnimation(t, h, `kaiju.animation.paste{clipboard={}}`, "revision")
	rejectAnimation(t, h, `local a=kaiju.animation a.cut{revision=a.current().revision,track=0,from=0,to=1}`, "unexpected")
	rejectAnimation(t, h, `local a=kaiju.animation a.paste{revision=a.current().revision,clipboard={tracks={{property="rotation",axis="x",keys={{time=0}}}}}}`, "finite value")
	for _, keys := range []string{
		"{time=0,value=1},{time=0,value=2}",
		"{time=1,value=2},{time=0,value=1}",
		"{time=-1,value=1}",
	} {
		rejectAnimation(t, h, `local a=kaiju.animation a.paste{revision=a.current().revision,clipboard={tracks={{property="rotation",axis="x",keys={`+keys+`}}}}}`, "increasing time")
	}
	run(t, h, `local a=kaiju.animation a.undo{revision=a.current().revision}`)
	run(t, h, `local a=kaiju.animation assert(#a.current().clip.tracks[1].keys==1) a.undo{revision=a.current().revision}`)
	run(t, h, `assert(kaiju.animation.current().clip.tracks[1].keys[1].time==1)`)
}

func TestAnimationAdjacentKey(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `
		local a=kaiju.animation
		a.new{name="Jump",duration=1,tracks={
			{property="position",axis="x",keys={{time=0,value=1},{time=0.75,value=2}}},
			{property="position",axis="y",keys={{time=0.25,value=1},{time=0.75,value=2}}}
		}}
		a.preview{adjacent="next"}
	`)
	run(t, h, `local a=kaiju.animation assert(a.current().time==0.25) a.preview{adjacent="next",track=0}`)
	run(t, h, `local a=kaiju.animation assert(a.current().time==0.75) a.preview{adjacent="next"}`)
	run(t, h, `local a=kaiju.animation assert(a.current().time==0.75) a.preview{adjacent="previous",track=0}`)
	run(t, h, `assert(kaiju.animation.current().time==0)`)
	rejectAnimation(t, h, `kaiju.animation.preview{track=0}`, "requires adjacent")
	rejectAnimation(t, h, `kaiju.animation.preview{adjacent="next",track=2}`, "unknown track")
	rejectAnimation(t, h, `kaiju.animation.preview{adjacent="previous",frame=1}`, "omit time")
}

func TestAnimationWorkspaceExample(t *testing.T) {
	vulkan := os.Getenv("KAIJU_TEST_VULKAN") == "1"
	if vulkan {
		studioSDK(t)
	}
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `kaiju.stage.current():create("cube",{name="Display"})`)
	script, err := os.ReadFile("../../../docs/examples/automation/animation_workspace.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, string(script))
	if vulkan {
		var initial []byte
		for _, at := range []float64{0, 1} {
			opts, _ := json.Marshal(Args{"target": "animation", "time": at, "width": 192, "height": 192,
				"eye": []int{0, 1, 5}, "lookAt": []int{0, 1, 0}})
			result, err := h(t.Context(), "capture", opts)
			if err != nil {
				t.Fatal(err)
			}
			meta := result.Data.(Args)
			if len(result.PNG) == 0 || meta["target"] != "animation" || meta["time"] != at || bytes.Equal(initial, result.PNG) {
				t.Fatalf("expected distinct animation frame at %g, got %v", at, meta)
			}
			initial = result.PNG
		}
	}
	run(t, h, `
		local d=kaiju.animation.current()
		assert(d.clip.name=="Rise" and d.time==0.5 and d.isolated)
		assert(kaiju.stage.current():get("Display").position[2]==0)
	`)
}

func TestAnimationWorkspaceSession(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `
		assert(kaiju.supports("animation.workspace"))
		local spec=kaiju.describe("animation.patch").schema
		assert(spec.classes.KaijuAnimationKey[1].name=="time")
		local target=kaiju.capture.targets{target="animation"}
		assert(target.types.owner=="string" and target.types.links=="object" and target.types.isolated=="boolean")
		local s=kaiju.stage.current()
		s:create("cube",{name="Door"})
		s:create("cube",{name="Knob"})
	`)
	run(t, h, `
		local a=kaiju.animation
		local s=kaiju.stage.current()
		assert(#a.targets()==2 and #a.targets{owner="Door"}[1].fields==9)
		local d=a.new{name="Open",duration=2,fps=30}
		local ch=a.targets{owner="Knob"}[1].fields[6].channel
		assert(ch.property=="rotation" and ch.axis=="z")
		ch.target="handle"
		d=a.patch{revision=d.revision,operations={
			{op="key",channel=ch,key={time=0,value=0,interpolation="cubic",out=45}},
			{op="key",track=0,key={time=1,value=45,["in"]=45}},
			{op="marker",marker={name="Turned",time=1}},
			{op="state",track=0,state={solo=true}}
		}}
		assert(d.canUndo and d.states[1].solo and d.clip.markers[1].time==1)
		assert(a.evaluate{frame=15}.values[1].value==22.5)
		a.preview{owner="Door",links={handle=s:get("Knob").id},isolated=true,frame=15}
	`)
	// Check capture preflight without launching a Vulkan worker. Specifying the
	// same owner by name preserves its temporary links up to renderer validation.
	for _, tc := range []struct{ args, want string }{
		{`{"target":"animation","owner":"Door","width":1}`, "64..4096"},
		{`{"target":"animation","owner":"Knob"}`, "unbound target"},
		{`{"target":"animation","links":{}}`, "unbound target"},
		{`{"target":"animation","revision":"stale"}`, "changed"},
	} {
		if _, err := h(t.Context(), "capture", json.RawMessage(tc.args)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s expected %q, got %v", tc.args, tc.want, err)
		}
	}
	rejectAnimation(t, h, `kaiju.animation.preview{links={}}`, "unbound target")
	run(t, h, `
		local a=kaiju.animation
		local d=a.current()
		local s=kaiju.stage.current()
		assert(s:get("Knob").rotation[3]==0 and d.links.handle==s:get("Knob").id)
		assert(d.time==0.5 and d.owner==s:get("Door").id and d.isolated and d.loop)
		a.undo{revision=d.revision}
	`)
	run(t, h, `local a=kaiju.animation local d=a.current() assert(d.canRedo and #a.evaluate().values==0) a.redo{revision=d.revision}`)
	rejectAnimation(t, h, `kaiju.animation.patch{revision="stale",operations={{op="removeTrack",track=0}}}`, "revision changed")
	rejectAnimation(t, h, `local a=kaiju.animation a.patch{revision=a.current().revision,operations={{op="removeTrack",track=0},{op="removeKey",track=0,from=0}}}`, "unknown track")
	rejectAnimation(t, h, `kaiju.animation.preview{time=0.7} error("cancel")`, "cancel")
	rejectAnimation(t, h, `local a=kaiju.animation a.patch{revision=a.current().revision,operations={{op="delete",track=0,from=0,to=1}}}`, "unexpected")
	rejectAnimation(t, h, `kaiju.animation.save{path="../unsafe.kanim"}`, "Content/")
	run(t, h, `local a=kaiju.animation local d=a.current() assert(d.time==0.5 and d.dirty and #d.clip.tracks==1) a.save{path="Content/Open.kanim"}`)
	run(t, h, `
		local a=kaiju.animation
		local d=a.current()
		assert(d.id~="" and not d.dirty)
		local saved=a.current{path="Content/Open.kanim"}
		assert(not saved.states[1].solo)
		a.assign{owner="Door",name="Open",id=d.id,links=d.links}
		kaiju.stage.current():save("Demo")
	`)
	run(t, h, `
		local a=kaiju.animation
		local d=a.open{id=a.current().id}
		a.patch{revision=d.revision, operations={{op="stretch",from=0,to=1,factor=2}}}
		a.save()
	`)
	reopened, err := authoring.Open(root, "Demo")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	ro := Session("headless", &Offline{Current: reopened}, Permissions{}).Handler()
	run(t, ro, `
		local a=kaiju.animation
		local d=a.open{path="Content/Open.kanim"}
		assert(d.clip.markers[1].time==2 and not d.dirty)
		assert(a.evaluate{time=1}.values[1].value==22.5)
		assert(a.targets{owner="Door"}[2].slot=="handle")
		a.preview{owner="Door",time=1}
	`)
	rejectAnimation(t, ro, `kaiju.animation.save()`, "save permission")
	file := filepath.Join(root, "Content", "Open.kanim")
	old, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	changed := append(old, ' ')
	if err := os.WriteFile(file, changed, 0600); err != nil {
		t.Fatal(err)
	}
	rejectAnimation(t, h, `kaiju.animation.save()`, "changed on disk")
	if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, changed) {
		t.Fatal("lost external edit", err)
	}
}

func TestAnimationWorkspaceProperties(t *testing.T) {
	_, o := contentProject(t)
	type Motor struct {
		Level float32 `field:"level" animate:"true" clamp:"0,1"`
	}
	motor := codegen.GeneratedTypeFromValue("motor", Motor{})
	motor.Metadata = `{"version":1,"cues":[{"name":"click","args":[{"name":"level","type":"float"}]}]}`
	o.Current.Bindings = project.ComponentBindings{motor}
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `
		local a=kaiju.animation
		local d=a.new{name="Motor",duration=1,tracks={{component="motor",property="level",keys={{time=0,value=0},{time=1,value=1}}}}}
		a.patch{revision=d.revision,operations={{op="cue",cue={time=0.5,component="motor",event="click",args={0.7},reverse=true}}}}
		local events=a.trace{mode="pingpong",to=2}.events
		assert(#events==2 and events[2].elapsed==1.5)
		a.save{path="Content/Motor.kanim"}
	`)
	rejectAnimation(t, h, `local a=kaiju.animation a.patch{revision=a.current().revision,operations={{op="key",track=0,key={time=1,value=20}}}} a.save()`, "invalid animation value")
	rejectAnimation(t, h, `local a=kaiju.animation a.patch{revision=a.current().revision,operations={{op="cue",cue={time=0,component="motor",event="other"}}}} a.save()`, "no cue")
	run(t, h, `assert(kaiju.animation.evaluate{time=1}.values[1].value==1)`)
}

type animationEditor struct {
	*Offline
	snapshot Args
	revision string
}

func (e *animationEditor) Invoke(_ context.Context, name string, a Args) (any, error) {
	switch name {
	case "animation.current":
		return e.snapshot, nil
	case "animation.preview":
		if a["revision"] != e.revision {
			return nil, errors.New("concurrent edit")
		}
		e.snapshot = a
		return true, nil
	}
	return nil, errors.New("unexpected editor call")
}

func TestAnimationWorkspaceLiveConflict(t *testing.T) {
	o, _ := testSession()
	m, err := animationdoc.NewDraft(animation.Clip{Name: "One", Duration: 1})
	if err != nil {
		t.Fatal(err)
	}
	ed := &animationEditor{o, Args{"asset": authoring.AnimationAsset{Model: m}, "revision": "live", "loop": true}, "newer"}
	h := Session("editor", ed, Permissions{}).Handler()
	const script = `
		local a=kaiju.animation
		local r=a.current().revision
		a.patch{revision=r,operations={{op="settings",duration=2}}}
		a.preview{time=1.5,playing=true,autoKey=true,loop=false}
	`
	rejectAnimation(t, h, script, "concurrent edit")
	if m.Clip().Duration != 1 || m.CanUndo() {
		t.Fatal("leaked draft")
	}
	ed.revision = "live"
	run(t, h, script)
	run(t, h, `local d=kaiju.animation.current() assert(d.clip.duration==2 and d.playing and d.autoKey and not d.loop and d.time==1.5)`)
}
