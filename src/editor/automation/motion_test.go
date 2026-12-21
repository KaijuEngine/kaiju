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
}
