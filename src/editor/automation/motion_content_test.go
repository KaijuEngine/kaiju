package automation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
	runtime "kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/matrix"
)

const contentMotion = `local m=kaiju.motion
    assert(kaiju.supports('motion.content'))
    m.draw{version=1,width=64,height=32,duration=2,
        parameters={goal={type='number',default=48,max=64},color={type='color',default='#f00'}},
        shapes={{type='circle',id='dot',x=16,y=16,radius=6,fill={param='color'}}},
        moments={{id='impact',time=1}},events={{id='ding',at='impact'}},
        tracks={{id='slide',target='dot',property='x',from=16,to='$goal',endAt='impact',duration=1}}}
`

func TestMotionFreezeProceduralFrame(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local m=kaiju.motion
	m.draw{version=1,width=128,height=64,duration=2,seed=21,
	    parameters={goal=80,ink={type="color",default="#fa0"}},
	    shapes={{type="circle",id="shape1",radius=8,y=12,fill={param="ink"}}},
	    tracks={{id="slide",target="shape1",property="x",from=10,to="$goal",duration=2}},
	    script=[[if time==2 then error("frame failure") end
	        return {{type="group",children={
	            {type="circle",x=time*width,y=height/2,radius=math.random(6,10)},
	            {type="circle",id="shape2",x=parameters.goal,y=50,radius=5}
	        }}}]]}
	m.seek{time=.5}`)
	png := func() []byte {
		r, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion"}`))
		if err != nil {
			t.Fatal(err)
		}
		return r.PNG
	}
	before := png()
	motionDenied(t, h, `kaiju.motion.freeze{revision='stale'}`, "changed")
	motionDenied(t, h, `local m=kaiju.motion;m.freeze{revision=m.inspect().draftRevision,time=2}`, "frame failure")
	run(t, h, `local m=kaiju.motion
	local original=m.inspect().draftRevision
	local next=m.freeze{revision=original}
	local d=m.inspect().drawing
	assert(d.seed==nil and d.script==nil and d.shapes[1].fill.param=="ink")
	assert(d.shapes[2].id=="shape3" and d.shapes[2].children[1].id=="shape4")
	assert(m.sample{time=1}.objects.shape4.x==64 and m.sample{time=1}.objects.shape1.x==45)
	local prev=m.undo{revision=next.draftRevision}
	assert(prev.draftRevision==original and m.inspect().drawing.seed==21)
	m.redo{revision=prev.draftRevision}`)
	if !bytes.Equal(before, png()) {
		t.Fatal("conversion changed graphics at sampled time")
	}
	motionDenied(t, h, `local m=kaiju.motion;m.freeze{revision=m.inspect().draftRevision}`, "no frame script")
}

func TestMotionContentSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			root, o := contentProject(t)
			h := Session(mode, motionLive{o}, Permissions{Save: true}).Handler()
			result := run(t, h, contentMotion+`
                local rev=m.inspect().draftRevision
                local a=m.patch{revision=rev,edits={
                    {op="shape.update",id="dot",values={y=18}},
                    {op="moment.update",id="impact",values={time=1.5}}}}
                assert(m.sample{time=1}.objects.dot.x==32)
                local b=m.undo{revision=a.draftRevision}
                assert(m.sample{time=1}.objects.dot.y==16 and b.draftRevision==rev)
                m.redo{revision=b.draftRevision}
                m.set{parameters={color="#0f0",goal=40}}
                assert(m.sample{time=1}.objects.dot.x==28 and m.inspect().drawing.parameters.goal.max==64)
                m.save{path='Content/Motion/Banner.kmotion'}`)
			action := result.Data.(Args)["action"].(Args)
			id := action["id"].(string)
			path := action["path"].(string)
			if id == "" || path != "Content/Motion/Banner.kmotion" {
				t.Fatal(action)
			}
			before, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion","time":1}`))
			if err != nil {
				t.Fatal(err)
			}
			fresh, err := authoring.Open(root, "")
			if err != nil {
				t.Fatal(err)
			}
			defer fresh.Close()
			src, doc, err := fresh.OpenMotionAsset("", id)
			if err != nil || src.Revision != action["revision"] {
				t.Fatal(src, err)
			}
			c, err := doc.Compile(nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			pose, err := c.Canvas.AtTime(c.FrameTime(60))
			if err != nil || pose.Snapshot()["dot"].(Args)["x"] != matrix.Float(28) || c.Events[0].Time != 1.5 {
				t.Fatal(c, err)
			}
			other := Session(mode, motionLive{&Offline{Current: fresh}}, Permissions{Save: true}).Handler()
			run(t, other, fmt.Sprintf(`local m=kaiju.motion; m.open{id=%q}; assert(m.validate().valid)`, id))
			after, err := other(t.Context(), "capture", json.RawMessage(`{"target":"motion","time":1}`))
			if err != nil || len(before.PNG) == 0 || !bytes.Equal(before.PNG, after.PNG) {
				t.Fatal("reopened pixels differ", err)
			}
			run(t, other, `local m=kaiju.motion
                local d=m.inspect()
                m.patch{revision=d.draftRevision,edits={{op='shape.update',id='dot',values={radius=3}}}}
                m.save{path=d.path,revision=d.revision}`)
			motionDenied(t, h, `local m=kaiju.motion;local d=m.inspect();m.save{path=d.path,revision=d.revision}`, "changed")
			motionDenied(t, h, `kaiju.motion.patch{revision="stale",edits={{op="shape.remove",id="dot"}}}`, "changed")
			motionDenied(t, h, `local m=kaiju.motion;m.patch{revision=m.inspect().draftRevision,edits={{op="shape.remove",id="dot"}}}`, "target")
			run(t, h, `local m=kaiju.motion
                assert(m.sample{time=1}.objects.dot.y==18)
                local d=m.open{path="Content/Motion/Banner.kmotion"}
                m.patch{revision=d.draftRevision,edits={{op="shape.update",id="dot",values={radius=6}}}}
                m.save{path=d.path,revision=d.revision}`)
			raw, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				t.Fatal(err)
			}
			restored, err := runtime.Decode(raw)
			if err != nil || restored["shapes"].([]any)[0].(Args)["radius"] != float64(6) {
				t.Fatal(restored, err)
			}
			run(t, h, fmt.Sprintf(`local m=kaiju.motion
                m.draw{version=1,width=128,height=64,shapes={{type='instance',id='nested',asset=%q,overrides={goal=56}}}}
                assert(m.sample{time=1}.objects['nested/dot'].x==36)
                m.save{path='Content/Linked.kmotion'}`, id))
			run(t, h, `local m=kaiju.motion;m.open{path="Content/Linked.kmotion"}; assert(m.validate().valid)`)
		})
	}
}

func TestMotionContentMigrationAndGrants(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	save := `m.save{path="Content/Intro.kmotion"}`
	motionDenied(t, Session("headless", o, Permissions{}).Handler(), motionSource+save, "save permission")
	motionDenied(t, h, motionSource+save+`; error("rollback")`, "rollback")
	motionDenied(t, h, motionSource+`m.save{path="../Intro.kmotion"}`, "Content/")
	run(t, h, motionSource+save)
	raw, err := os.ReadFile(filepath.Join(root, "Content", "Intro.kmotion"))
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = runtime.References(raw)
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, `local m=kaiju.motion;m.open{path="Content/Intro.kmotion"};assert(m.sample{time=1}.objects.dot.x==32)`)
}
