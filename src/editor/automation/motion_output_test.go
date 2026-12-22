package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

const motionSource = `local m=kaiju.motion
	m.draw{width=64,height=32,duration=2,parameters={goal=48},
		shapes={{type="circle",id="dot",x=16,y=16,radius=6,fill="#FF000080"}},
		tracks={{target="dot",property="x",from=16,to="$goal",duration=2}}}
`

func TestMotionProduction(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			project, o := contentProject(t)
			out := filepath.Join(project, "Motion")
			server := httptest.NewServer(mcp.HTTPHandler("test", Session(mode, motionLive{o}, Permissions{Save: true}).Handler()))
			defer server.Close()
			h := mcp.Client(server.URL+"/mcp", "test")
			save := run(t, h, motionSource+`
				assert(kaiju.supports("motion.production"))
				local v=m.validate()
				assert(v.valid and #v.frames==3 and v.tracks==1 and v.frames[2].time==1)
				m.save{name="Intro"}`)
			action := save.Data.(Args)["action"].(Args)
			old := action["revision"].(string)
			if old == "" || action["path"] != "Motion/Intro.motion.json" {
				t.Fatal(action)
			}
			// Edit in another session, reopen in the first, then restore.
			edit := Session(mode, motionLive{o}, Permissions{Save: true}).Handler()
			run(t, edit, `local m=kaiju.motion
				local saved=m.open{name="Intro"}
				assert(m.sample{time=1}.objects.dot.x==32)
				m.set{parameters={goal=40}}
				m.save{name="Intro",revision=saved.revision}`)
			motionDenied(t, h, fmt.Sprintf(`kaiju.motion.save{name="Intro",revision=%q}`, old), "changed")
			run(t, h, `local m=kaiju.motion
				local saved=m.open{name="Intro"}
				assert(m.sample{time=1}.objects.dot.x==28)
				m.set{parameters={goal=48}}
				m.save{name="Intro",revision=saved.revision}`)
			run(t, edit, `local m=kaiju.motion
				m.open{name="Intro"}
				assert(m.sample{time=1}.objects.dot.x==32)
				m.seek{time=.75}
				m.export{name="still.png",time=1}`)
			still, err := os.ReadFile(filepath.Join(out, "still.png"))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(still))
			if err != nil {
				t.Fatal(err)
			}
			if _, _, _, alpha := img.At(32, 16).RGBA(); alpha != 128*257 {
				t.Fatal("alpha", alpha)
			}
			capture, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion","time":1}`))
			if err != nil || !bytes.Equal(still, capture.PNG) {
				t.Fatal("export differs from capture", err)
			}
			run(t, edit, `local m=kaiju.motion
				assert(m.inspect().time==.75)
				m.export{name="frames",time=.5,fps=2,frames=3}`)
			mid, err := os.ReadFile(filepath.Join(out, "frames", "000001.png"))
			if err != nil || !bytes.Equal(mid, still) {
				t.Fatal("wrong sample", err)
			}
			motionDenied(t, edit, `kaiju.motion.export{name="still.png"}`, "exist")
			motionDenied(t, edit, `kaiju.motion.save{name="Intro"}`, "already exists")
		})
	}
}

func motionDenied(t *testing.T, h mcp.Handler, script, message string) {
	t.Helper()
	raw, _ := json.Marshal(Args{"script": script})
	_, err := h(t.Context(), "execute", raw)
	if err == nil || !strings.Contains(err.Error(), message) {
		t.Fatalf("%s: expected %q, got %v", script, message, err)
	}
}

func TestMotionProductionRollback(t *testing.T) {
	project, o := contentProject(t)
	readonly := Session("headless", o, Permissions{}).Handler()
	h := Session("headless", o, Permissions{Save: true}).Handler()
	for _, write := range []string{`m.export{name="still.png"}`, `m.save{name="Intro"}`} {
		motionDenied(t, readonly, motionSource+write, "save permission")
		motionDenied(t, h, motionSource+write+` error("failed-script")`, "failed-script")
		motionDenied(t, h, motionSource+write+` m.pause()`, "last")
	}
	for _, cmd := range []string{
		`m.open{name="../outside"}`, `m.export{name="../still.png"}`, `m.save{name="bad.json"}`,
		`m.validate{times={-1}}`, `m.export{name="tiny.mp4",width=3,height=4,fps=2,frames=4}`,
	} {
		motionDenied(t, h, motionSource+cmd, "")
	}
	release, err := authoring.AcquireEditorLock(project)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	motionDenied(t, h, motionSource+`m.export{name="still.png"}`, "project is busy")
	if _, err := os.Stat(filepath.Join(project, "Motion")); !os.IsNotExist(err) {
		t.Fatal("failed writes touched output folder", err)
	}
	run(t, h, `assert(not kaiju.motion.inspect().ready)`)
}

func TestMotionProductionFrameDiagnostics(t *testing.T) {
	project, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.motion
		m.draw{width=16,height=16,duration=2,script=[[if time>=1 then error("missing data") end return {}]]}
		m.seek{time=.5}
		local r=m.validate{times={0,1}}
		assert(not r.valid and r.frames[1].error==nil and string.find(r.frames[2].error,"missing data"))
		assert(m.inspect().time==.5)`)
	motionDenied(t, h, `kaiju.motion.export{name="frames",fps=1,frames=2}`, "missing data")
	if _, err := os.Stat(filepath.Join(project, "Motion", "frames")); !os.IsNotExist(err) {
		t.Fatal("partial sequence", err)
	}
}

type revokedMotionWriter struct {
	motionLive
	checks int
}

func (o *revokedMotionWriter) CheckProjectWrite(ctx context.Context, d *Document) error {
	o.checks++
	if end, ok := ctx.Deadline(); !ok || time.Until(end) < time.Minute {
		return errors.New("export still has the Lua script deadline")
	}
	if o.checks > 1 {
		return errors.New("grant revoked")
	}
	return o.Offline.CheckProjectWrite(ctx, d)
}

func TestMotionProductionRechecksGrant(t *testing.T) {
	project, o := contentProject(t)
	a := &revokedMotionWriter{motionLive: motionLive{o}}
	h := Session("editor", a, Permissions{Save: true}).Handler()
	motionDenied(t, h, motionSource+`m.export{name="frames",fps=2,frames=2}`, "grant revoked")
	if _, err := os.Stat(filepath.Join(project, "Motion", "frames")); !os.IsNotExist(err) {
		t.Fatal("unapproved sequence", err)
	}
	run(t, h, `assert(not kaiju.motion.inspect().ready)`)
}

func TestMotionProductionGuide(t *testing.T) {
	old := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = old })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
	_, o := contentProject(t)
	guide, err := os.ReadFile("../../../docs/engine/motion_automation.md")
	if err != nil {
		t.Fatal(err)
	}
	_, standalone, _ := strings.Cut(string(guide), "## Save and edit a composition")
	examples := strings.Split(standalone, "```lua")
	if len(examples) != 4 {
		t.Fatal("expected create, edit and export examples")
	}
	for i, block := range examples[1:] {
		script, _, _ := strings.Cut(block, "```")
		if i == 2 {
			// The CPU exporter exercises the same operation without an encoder.
			script = strings.Replace(script, "Transfer.mp4", "Transfer", 1)
			script = strings.Replace(script, "frames=60", "frames=2", 1)
		}
		h := Session("headless", o, Permissions{Save: true}).Handler()
		if run(t, h, script).Data.(Args)["action"] == nil {
			t.Fatalf("example %d did not produce output", i+1)
		}
	}
	run(t, Session("headless", o, Permissions{}).Handler(), `local m=kaiju.motion
		m.open{name="Transfer"}
		local pose=m.sample{time=2}.objects
		assert(pose.dot.x==480 and pose.caption.text=="Transfer")
		assert(m.validate().valid)`)
}
