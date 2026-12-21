package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"net/http/httptest"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"kaijuengine.com/automation/mcp"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// Motion previews belong to the session. They must never dispatch a live
// viewport capture, even when the editor currently has another workspace open.
type motionLive struct{ *Offline }

func (m motionLive) Capture(context.Context, Args) (mcp.Result, error) {
	return mcp.Result{}, errors.New("unexpected viewport capture")
}

func TestMotionSessions(t *testing.T) {
	old := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = old })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
	_, o := contentProject(t)
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			h := Session(mode, motionLive{o}, Permissions{}).Handler()
			call := func(tool string, a Args) (mcp.Result, error) {
				raw, err := json.Marshal(a)
				if err != nil {
					t.Fatal(err)
				}
				return h(t.Context(), tool, raw)
			}
			if _, err := call("inspect", Args{"query": "motion.draw"}); err == nil {
				t.Fatal("inspect mutated preview")
			}
			capture := Args{"target": "motion"}
			if _, err := call("capture", capture); err == nil {
				t.Fatal("captured before draw")
			}
			script := `
            local m=kaiju.motion
            assert(kaiju.supports('motion') and not m.inspect().ready)
            assert(m.measure{text="abc",size=20}.width>10)
            local p=m.path{commands={{"M",0,0},{"L",30,40}},t=.5}
            assert(p.point[1]==15 and p.point[2]==20 and p.length==50)
            m.draw{width=40,height=40,shapes={{type="rect",width=40,height=40,fill="#F00"}}}
            assert(m.inspect().drawing.width==40)
            `
			result, err := call("execute", Args{"script": script, "capture": capture})
			if err != nil {
				t.Fatal(err)
			}
			for _, bad := range []string{
				`kaiju.motion.draw{width=10,height=10,shapes={}} error("rollback")`,
				`kaiju.motion.draw{width=10,height=10,shapes={{type="image",width=4,height=4,key="../secret.png"}}}`,
				`kaiju.motion.draw{width=10,height=10,shapes={{type="rect",width=4,height=4,fill="#zyx"}}}`,
			} {
				if _, err = call("execute", Args{"script": bad}); err == nil {
					t.Fatal("accepted", bad)
				}
			}
			again, err := call("capture", capture)
			if err != nil || !bytes.Equal(result.PNG, again.PNG) {
				t.Fatal("failed script altered preview", err)
			}
			if _, err = call("capture", Args{"target": "motion", "width": 4097}); err == nil {
				t.Fatal("accepted oversized capture")
			}
			edit := `local d=kaiju.motion.inspect().drawing d.shapes[1].fill="#0F0" kaiju.motion.draw(d)`
			after, err := call("execute", Args{"script": edit, "capture": capture})
			if err != nil {
				t.Fatal(err)
			}
			for i, raw := range [][]byte{result.PNG, after.PNG} {
				img, err := png.Decode(bytes.NewReader(raw))
				if err != nil || img.Bounds().Dx() != 40 {
					t.Fatal("invalid capture", err)
				}
				r, g, _, _ := img.At(20, 20).RGBA()
				if (r > g) != (i == 0) {
					t.Fatal("expected red then green", r, g)
				}
			}
		})
	}
}

func TestMotionExampleHTTP(t *testing.T) {
	old := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = old })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	srv := httptest.NewServer(mcp.HTTPHandler("test-key", h))
	defer srv.Close()
	client := mcp.Client(srv.URL+"/mcp", "test-key")
	script, err := os.ReadFile("../../../docs/examples/automation/motion.lua")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(Args{"script": string(script)})
	if _, err = client(t.Context(), "execute", raw); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{1280, 720}, {800, 600}} {
		raw, _ = json.Marshal(Args{"target": "motion", "width": size[0], "height": size[1]})
		r, err := client(t.Context(), "capture", raw)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil || img.Bounds().Dx() != size[0] || img.Bounds().Dy() != size[1] {
			t.Fatal("capture dimensions", err)
		}
		x, y := 795*size[0]/1280, size[1]/2+50*size[0]/1280
		red, green, _, _ := img.At(x, y).RGBA()
		if green < 50000 || green <= red {
			t.Fatal("missing end marker")
		}
	}
	for _, example := range []struct {
		name string
		at   float64
	}{{"title", 2.5}, {"chart", 2.5}, {"harmonics", 1.5}} {
		t.Run(example.name, func(t *testing.T) {
			source, err := os.ReadFile("../../../docs/examples/automation/motion-" + example.name + ".lua")
			if err != nil {
				t.Fatal(err)
			}
			call := func(tool string, a Args) []byte {
				t.Helper()
				raw, err := json.Marshal(a)
				if err != nil {
					t.Fatal(err)
				}
				result, err := client(t.Context(), tool, raw)
				if err != nil {
					t.Fatal(err)
				}
				return result.PNG
			}
			capture := Args{"target": "motion", "width": 480, "height": 270}
			preview := call("execute", Args{"script": string(source), "capture": capture})
			if len(preview) == 0 {
				t.Fatal("missing example preview")
			}
			call("execute", Args{"script": "kaiju.motion.seek{time=0}"})
			if bytes.Equal(preview, call("capture", capture)) {
				t.Fatal("static preview")
			}
			capture["time"] = example.at
			if !bytes.Equal(preview, call("capture", capture)) {
				t.Fatal("timestamp and cursor differ")
			}
		})
	}
}

func TestMotionPlayback(t *testing.T) {
	_, o := contentProject(t)
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := Session(mode, motionLive{o}, Permissions{}).Handler()
				call := func(tool string, a Args, ok bool) mcp.Result {
					t.Helper()
					raw, err := json.Marshal(a)
					if err != nil {
						t.Fatal(err)
					}
					result, err := h(t.Context(), tool, raw)
					if (err == nil) != ok {
						t.Fatalf("%s %s: expected success=%v, got %v", tool, raw, ok, err)
					}
					return result
				}
				run := func(src string) {
					t.Helper()
					call("execute", Args{"script": "local m=kaiju.motion\n" + src}, true)
				}
				current := Args{"target": "motion"}
				for _, name := range []string{"animate", "play", "pause", "set", "seek"} {
					call("inspect", Args{"query": "motion." + name}, false)
				}
				call("inspect", Args{"query": "motion.sample"}, false)
				run(`
					assert(kaiju.supports("motion.animation"))
					m.draw{width=64,height=64,parameters={goal=48},shapes={
						{type="circle",id="ball",x=16,y=16,radius=5,fill="#F00"}
					}}
					assert(m.animate{target="ball",property="x",from=16,to="$goal",duration=2}.duration==2)
					assert(m.inspect().drawing.tracks[1].to=="$goal")
					assert(m.sample{time=1}.objects.ball.x==32)
					assert(m.inspect().time==0)
					m.play{speed=2}
				`)
				time.Sleep(500 * time.Millisecond)
				played := call("capture", current, true)
				want := call("capture", Args{"target": "motion", "time": 1}, true)
				if !bytes.Equal(played.PNG, want.PNG) {
					t.Fatal("playback and seek differ")
				}
				img, err := png.Decode(bytes.NewReader(played.PNG))
				if err != nil {
					t.Fatal(err)
				}
				if red, _, _, _ := img.At(32, 16).RGBA(); red < 65000 {
					t.Fatal("missing midpoint")
				}
				end := call("capture", Args{"target": "motion", "time": 2}, true)
				if bytes.Equal(end.PNG, want.PNG) {
					t.Fatal("capture ignored explicit time")
				}
				run(`assert(m.pause().time==1)`)
				time.Sleep(3 * time.Second)
				run(`
					assert(m.inspect().time==1 and not m.inspect().playing)
					m.play{loop=true,pingPong=true,speed=1}
				`)
				time.Sleep(1500 * time.Millisecond)
				run(`assert(m.sample().time==1.5)`)
				time.Sleep(500 * time.Millisecond)
				run(`
					assert(m.pause().time==1)
					m.set{parameters={goal=56}}
					assert(m.sample().objects.ball.x==36)
					m.play{loop=false,pingPong=false,speed=-1}
				`)
				time.Sleep(500 * time.Millisecond)
				run(`assert(m.pause().time==.5)`)
				for _, bad := range []string{
					`m.set{parameters={goal=48}} m.seek{time=2} m.play() error("rollback")`,
					`m.set{parameters={typo=24}}`,
					`m.animate{target="ball",property="opacity",from=0,to=1,duration=2} error("rollback")`,
					`m.animate{target="missing",property="rotation",from=0,to=360,duration=2}`,
					`m.seek{time=-1}`,
					`m.play{speed=0}`,
					`m.draw{width=32,height=32,duration=2,shapes={},script="error('invalid frame')"}`,
				} {
					call("execute", Args{"script": "local m=kaiju.motion " + bad}, false)
				}
				call("capture", Args{"target": "motion", "time": -1}, false)
				run(`
					local p=m.inspect()
					assert(not p.playing and p.time==.5 and p.drawing.parameters.goal==56 and #p.drawing.tracks==1)
					m.draw(p.drawing)
					assert(m.seek{time=1}.time==1 and m.sample().objects.ball.x==36)
				`)
				call("inspect", Args{"query": "motion.sample", "params": Args{"time": 1}}, true)
				run(`
					m.draw{width=64,height=64,duration=2,shapes={},parameters={step=16},script=[[
						return {{type="rect",id="marker",width=10,height=10,x=parameters.step*time}}
					]]}
					m.seek{time=1}
					assert(m.sample().objects.marker.x==16)
				`)
				a := call("capture", current, true)
				run(`m.set{parameters={step=32}}`)
				b := call("capture", current, true)
				if bytes.Equal(a.PNG, b.PNG) {
					t.Fatal("parameter did not affect procedural graphics")
				}
				run(`m.draw(m.inspect().drawing) m.seek{time=1}`)
				restored := call("capture", current, true)
				if !bytes.Equal(b.PNG, restored.PNG) {
					t.Fatal("procedure changed after roundtrip")
				}
			})
		})
	}
}
