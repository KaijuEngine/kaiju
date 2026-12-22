package automation

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMotionListing(t *testing.T) {
	project, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, "assert(kaiju.motion.list().total==0)")
	folder := filepath.Join(project, "Motion")
	if err := os.MkdirAll(filepath.Join(folder, "shots"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"Intro.motion.json", "end.png", "clip.mp4", "shots/000000.png", "not-motion.txt", "!bad.webm", "draft.txt.motion.json"} {
		if err := os.WriteFile(filepath.Join(folder, file), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run(t, h, `local m=kaiju.motion
    local list=m.list()
    assert(list.total==4 and #list.items==4)
    assert(list.items[1].kind=="composition" and list.items[1].name=="Intro")
    assert(list.items[4].kind=="sequence" and list.items[4].path=="Motion/shots")
    local page=m.list{offset=1,limit=1}
    assert(page.total==4 and #page.items==1 and page.items[1].name=="clip.mp4" and page.items[1].bytes==2)`)
	for _, s := range []string{"list{offset=-1}", "list{limit=0}", "probe{name='../bad.mp4'}"} {
		motionDenied(t, h, "kaiju.motion."+s, "")
	}
}

func TestMotionReview(t *testing.T) {
	if testing.Short() {
		t.Skip("export and decode MP4")
	}
	for _, exe := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(exe); err != nil {
			t.Skip(err)
		}
	}
	_, o := contentProject(t)
	writer := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, writer, motionSource+`m.export{name="Dot.mp4",width=128,height=64,fps=2,frames=4}`)
	// A fresh, read-only session can review an export without the drawing.
	for _, mode := range []string{"headless", "editor"} {
		h := Session(mode, motionLive{o}, Permissions{}).Handler()
		run(t, h, `local m=kaiju.motion
        assert(not m.inspect().ready)
        local v=m.probe{name=m.list().items[1].name}
        assert(v.frames==4 and v.duration==2 and v.fps==2 and v.codec=="h264" and v.width==128 and v.height==64)`)
		r, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion_review","name":"Dot.mp4","times":[1,0,1],"columns":3,"width":384,"height":64}`))
		if err != nil {
			t.Fatal(err)
		}
		cells := r.Data.(Args)["frames"].([]Args)
		if cells[0]["frame"] != 2 || cells[1]["frame"] != 0 || cells[2]["frame"] != 2 {
			t.Fatal(cells)
		}
		img, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range []int{64, 128 + 32, 256 + 64} {
			r, _, _, a := img.At(x, 32).RGBA()
			if r < 90*257 || a != 65535 {
				t.Errorf("cell at x=%d is blank", x)
			}
		}
		r, err = h(t.Context(), "capture", json.RawMessage(`{"target":"motion_review","name":"Dot.mp4","time":1}`))
		if err != nil || r.Data.(Args)["frame"] != 2 {
			t.Fatalf("%v %v", r.Data, err)
		}
		for _, bad := range []string{`"time":1,"times":[1]`, `"times":[]`, `"columns":2`, `"time":2`} {
			if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion_review","name":"Dot.mp4",`+bad+`}`)); err == nil {
				t.Errorf("accepted %s", bad)
			}
		}
	}
}
