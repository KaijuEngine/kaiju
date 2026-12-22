package automation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

func TestMotionAbsoluteReview(t *testing.T) {
	project, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.motion
 m.draw{width=128,height=64,duration=1,loop=true,pingPong=true,script=[[return {{type="circle",id="tip",radius=7,x=25*time,y=32}}]]}
 assert(m.seek{time=2}.time==1)
 local sample=m.sample{time=2}
 assert(sample.time==2 and sample.objects.tip.x==50)
 assert(m.inspect().time==1 and m.validate{times={2}}.valid)
 m.export{name="absolute.png",time=2}`)
	want, err := os.ReadFile(filepath.Join(project, "Motion", "absolute.png"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion","time":2}`))
	if err != nil || !bytes.Equal(got.PNG, want) {
		t.Fatal("capture differs from absolute export", err)
	}
	sheet, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion","times":[1,2],"columns":2,"width":256,"height":64}`))
	if err != nil {
		t.Fatal(err)
	}
	frames := sheet.Data.(Args)["frames"].([]Args)
	if frames[1]["time"] != float64(2) || frames[1]["rmse"] == float64(0) {
		t.Fatal(frames)
	}
}

func TestMotionSampleLayout(t *testing.T) {
	old := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = old })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `local m=kaiju.motion
 m.draw{width=200,height=100,shapes={
 {type="path",id="route",trim={.25,.75},commands={{"M",10,10},{"L",110,10}}},
 {type="group",x=50,y=50,opacity=.5,children={{type="text",id="title",size=24,text="AB"}}}},
 tracks={{target="route",property="trimEnd",from=0,to=1,duration=1},
 {target="title",property="opacity",unit="glyph",stagger=.5,from=0,to=1,duration=1}}}
 assert(m.sample().objects.title.glyphs==nil)
 local o=m.sample{time=.5,glyphs=true}.objects
 assert(o.route.trimEnd==.5 and o.route.trimStart==.25 and o.route.pathLength==25)
 local g=o.title.glyphs
 assert(#g==2 and g[1].x>0 and g[2].x>g[1].x and g[1].width>0)
 assert(g[1].opacity==.25 and g[2].opacity==0)`)
}

func TestMotionJobs(t *testing.T) {
	project, o := contentProject(t)
	s := Session("headless", o, Permissions{Save: true})
	defer s.Shutdown()
	h := s.Handler()
	start := func(name string, frames int) string {
		v := run(t, h, motionSource+fmt.Sprintf(`m.export{async=true,name=%q,fps=2,frames=%d}`, name, frames))
		return v.Data.(Args)["action"].(Args)["jobId"].(string)
	}
	status := func(id string) Args {
		raw, _ := json.Marshal(Args{"query": "motion.status", "params": Args{"jobId": id}})
		v, err := h(t.Context(), "inspect", raw)
		if err != nil {
			t.Fatal(err)
		}
		return v.Data.(Args)["result"].(Args)
	}
	wait := func(id, state string) {
		deadline := time.Now().Add(10 * time.Second)
		for {
			info := status(id)
			if info["state"] == state {
				return
			}
			if info["state"] == "failed" || time.Now().After(deadline) {
				t.Fatal(info)
			}
			time.Sleep(time.Millisecond * 5)
		}
	}
	motionDenied(t, h, motionSource+`m.export{name="never",fps=1,frames=2,async=true} error("rollback")`, "rollback")
	id := start("complete", 5)
	preview, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion","time":1}`))
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, "kaiju.motion.set{parameters={goal=15}}")
	wait(id, "succeeded")
	got, err := os.ReadFile(filepath.Join(project, "Motion", "complete", "000002.png"))
	if err != nil || !bytes.Equal(got, preview.PNG) || status(id)["completed"] != 5 {
		t.Fatal(err, status(id))
	}
	id = start("interrupted", 30000)
	motionDenied(t, h, fmt.Sprintf("kaiju.motion.cancel{jobId=%q} error('rollback')", id), "rollback")
	motionDenied(t, h, motionSource+"m.export{name='second',fps=2,frames=2,async=true}", "already running")
	run(t, h, fmt.Sprintf("kaiju.motion.cancel{jobId=%q}", id))
	wait(id, "cancelled")
	start("shutdown", 30000)
	s.Shutdown()
	for _, name := range []string{"never", "interrupted", "second", "shutdown"} {
		if _, err := os.Stat(filepath.Join(project, "Motion", name)); !os.IsNotExist(err) {
			t.Fatal("unexpected partial output", name, err)
		}
	}
}
