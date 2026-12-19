package automation

import (
	"encoding/json"
	"os"
	"testing"
)

func TestAnimationDirectionSession(t *testing.T) {
	vulkan := os.Getenv("KAIJU_TEST_VULKAN") == "1"
	if vulkan {
		studioSDK(t)
	}
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `kaiju.stage.current():create("cube",{name="Panel"})`)
	run(t, h, `local a=kaiju.animation
 local d=a.new{name="Swing",owner="Panel",duration=1,tracks={
 {property="rotation",axis="y",keys={{time=0,value=0},{time=1,value=90}}},
 {property="position",axis="x",keys={{time=0,value=0},{time=1,value=2}}}}}
 a.patch{revision=d.revision,operations={
 {op="marker",marker={name="Open",time=1}},
 {op="protect",kind="marker",index=0,protected=true},
 {op="check",check={name="Turn",kind="value",property="rotation",axis="y",value=90,marker="Open"}}}}
 assert(a.check().passed)
 a.preview{time=0.25}`)
	run(t, h, `local a=kaiju.animation
 local d=a.current()
 assert(a.analyze{samples=5}.distance>1.9)
 assert(#a.path{samples=7,point={1,0,0}}.path==7)
 local v=a.patch{revision=d.revision,operations={
 {op="recipe",recipe="overshoot",tracks={0},amount=0.2},
 {op="recipe",recipe="mirror",tracks={1}}}}
 assert(#v.clip.tracks[1].keys==3)
 a.variation{name="Pop",revision=v.revision}`)
	run(t, h, `local a=kaiju.animation
 local d=a.current()
 assert(#d.clip.tracks[1].keys==2)
 assert(a.variations().private[1]=="Pop")
 assert(a.compare{variation="Pop"}.maxSeparation>3.9)
 a.share{name="Pop",revision=d.revision}`)
	rejectAnimation(t, h, `local a=kaiju.animation a.accept{variation="Pop",revision=a.current().revision,candidateRevision="old"}`, "variation changed")
	run(t, h, `local a=kaiju.animation
 assert(a.variations().shared[1]=="Pop")
 local report=a.compare{variation="Pop",shared=true}
 local d=a.accept{variation="Pop",shared=true,revision=report.revision,candidateRevision=report.candidateRevision,tracks={0}}
 assert(#d.clip.tracks[1].keys==3 and d.clip.tracks[2].keys[2].value==2)
 a.preview{}`)
	run(t, h, `local a=kaiju.animation
 a.undo{revision=a.current().revision}`)
	run(t, h, `local a=kaiju.animation
 assert(#a.current().clip.tracks[1].keys==2)
 assert(a.check().passed)
 assert(a.current{variation="Pop"}.clip.tracks[2].keys[2].value==-2)
 local d=a.patch{revision=a.current().revision,operations={{op="protect",kind="key",track=1,index=1,protected=true}}}
 a.preview{}`)
	rejectAnimation(t, h, `local a=kaiju.animation a.accept{variation="Pop",revision=a.current().revision}`, "protected")
	rejectAnimation(t, h, `local a=kaiju.animation a.patch{revision=a.current().revision,operations={{op="removeMarker",index=0}}}`, "protected")
	rejectAnimation(t, h, `local a=kaiju.animation a.variation{name="Rollback",revision=a.current().revision} error("abort")`, "abort")
	run(t, h, `assert(#kaiju.animation.variations().private==1)`)
	if vulkan {
		result, err := h(t.Context(), "capture", json.RawMessage(`{"target":"animation","times":[0,1],"columns":2,"width":512,"height":256,"against":"Pop"}`))
		if err != nil {
			t.Fatal(err)
		}
		meta := result.Data.(Args)
		if len(result.PNG) == 0 || meta["target"] != "animation" || len(meta["frames"].([]Args)) != 4 {
			t.Fatal(meta)
		}
		frames := meta["frames"].([]Args)
		if frames[2]["rmse"].(float64) != 0 || frames[3]["rmse"].(float64) <= 0 {
			t.Fatal("comparison must match each pose to its own baseline", frames)
		}
	}
}
