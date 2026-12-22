package motion_workspace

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
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

// Only the editor shell is substituted. Exercise the MCP handler, Lua bridge,
// native authoring model, geometry, CPU renderer and real Content database.
type motionSession struct {
	*automation.Offline
	w *Workspace
}

type motionTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	doc *authoring.Document
}

func (e motionTestEditor) ProjectFileSystem() *project_file_system.FileSystem { return e.doc.Files }
func (e motionTestEditor) Cache() *content_database.Cache                     { return e.doc.Cache }
func (s motionSession) MotionWorkspace() automation.MotionWorkspace           { return s.w }
func (s motionSession) Capture(context.Context, fields) (mcp.Result, error) {
	return mcp.Result{}, errors.New("unexpected GPU capture")
}
func (s motionSession) Invoke(_ context.Context, name string, a fields) (any, error) {
	if name == "motion.current" {
		return s.w.AutomationState()
	}
	if name != "motion.preview" && name != "motion.workspace" {
		return nil, errors.New("unexpected operation " + name)
	}
	src, _ := a["source"].(authoring.MotionSource)
	data, _ := a["data"].([]byte)
	if err := s.w.Publish(src, data, str(a["editorRevision"]), a["opts"].(fields), nil); err != nil {
		return nil, err
	}
	state, err := s.w.AutomationState()
	delete(state, "data")
	return state, err
}

func TestMotionFXArtistRoundTrip(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"database", "Content"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "database", "project.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	doc, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	w := &Workspace{ed: motionTestEditor{doc: doc}}
	w.Host = engine.NewHost("Motion FX", nil, assets.NewMockDB(nil))
	w.newAsset()
	defer func() { w.comp.Canvas.Close() }()
	live := motionSession{&automation.Offline{Current: doc}, w}
	h := automation.Session("editor", live, automation.Permissions{Save: true}).Handler()
	call := func(code, wantError string) {
		t.Helper()
		raw, _ := json.Marshal(fields{"script": "local m=kaiju.motion; " + code})
		_, err := h(t.Context(), "execute", raw)
		if wantError != "" {
			if err == nil || !strings.Contains(err.Error(), wantError) {
				t.Fatalf("expected %q from %s, got %v", wantError, code, err)
			}
		} else if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
	}
	call(`assert(kaiju.supports("motion.live"))
	m.draw{version=1,width=128,height=64,duration=2,
	  parameters={ink={type="color",default="#0ff"}},
	  shapes={{type="circle",id="dot",radius=9,x=20,y=20,fill={param="ink"}}},
	  moments={{id="land",time=1}},
	  tracks={{id="rise",target="dot",property="x",from=20,to=60,duration=1,endAt="land"}}}
	m.preview{time=1,select="dot",track="rise",mode="motion"}`, "")
	if w.track != "rise" || w.time != 1 || w.mode != "motion" || !w.Dirty() {
		t.Fatal("draft did not reach workspace")
	}
	call(`local d=m.current();assert(d.dirty and d.selection[1]=="dot")
	m.patch{revision=d.draftRevision,edits={{op="shape.update",id="dot",values={radius=7}}}}`, "")
	// The artist drags the object while the assistant still has an old snapshot.
	edits, err := canvasTranslate(w.shape("dot"), list(w.source["tracks"]), matrix.Vec2{10, 8})
	if err != nil || !w.apply(edits...) {
		t.Fatal("artist drag", err)
	}
	call(`m.preview{}`, "changed")
	call(`m.save{path="Content/Result.kmotion"}`, "changed")
	if _, err := os.Stat(filepath.Join(root, "Content", "Result.kmotion")); !os.IsNotExist(err) {
		t.Fatal("stale save reached disk")
	}
	artist := w.draft.Revision()
	call(`local d=m.current()
	assert(d.drawing.shapes[1].y==28 and d.drawing.tracks[1].to==70)
	assert(m.bounds{point={70,28},time=1}.id=="dot")
	assert(m.bounds{id="dot"}.visible)
	m.patch{revision=d.draftRevision,edits={
	  {op="shape.update",id="dot",values={radius=13}},
	  {op="track.update",id="rise",values={ease="outExpo"}}}}
	assert(m.validate().valid)`, "")
	if artist != w.draft.Revision() {
		t.Fatal("private edits leaked into the workspace")
	}
	sheet, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion","against":"current","times":[0.5,1],"width":256,"height":128}`))
	if err != nil || len(sheet.PNG) == 0 {
		t.Fatal("comparison", err)
	}
	frames := sheet.Data.(fields)["frames"].([]fields)
	if len(frames) != 4 || frames[2]["rmse"] == float64(0) || frames[3]["source"] != "draft" {
		t.Fatal(frames)
	}
	call(`m.preview{propose=true};error("abort")`, "abort")
	if w.proposal != nil {
		t.Fatal("aborted proposal committed")
	}
	call(`m.preview{propose=true}`, "")
	if w.proposal == nil || !w.after || w.draft.Revision() != artist {
		t.Fatal("proposal must remain separate")
	}
	call(`local d=m.current()
	assert(d.proposedDrawing.shapes[1].radius==13 and d.drawing.shapes[1].radius==9)
	m.workspace{editorRevision=d.editorRevision,time=.25}`, "")
	call(`local d=m.current(); assert(d.time==.25)
	m.workspace{editorRevision=d.editorRevision,review="before"}`, "")
	if w.after {
		t.Fatal("could not restore original preview")
	}
	if err := w.review("accept"); err != nil {
		t.Fatal(err)
	}
	w.Undo()
	if w.draft.Revision() != artist {
		t.Fatal("one undo must restore the artist's exact revision")
	}
	call(`m.workspace{editorRevision=m.current().editorRevision,history="redo"}`, "")
	call(`m.workspace{editorRevision=m.current().editorRevision,panel="objects",allTracks=true,pan={15,-10}}`, "")
	call(`local d=m.current();assert(d.panel=="objects" and d.allTracks and d.pan[1]==15 and d.pan[2]==-10)`, "")
	call(`local d=m.current()
	assert(d.drawing.shapes[1].radius==13 and d.drawing.shapes[1].y==28)
	assert(d.drawing.tracks[1].to==70 and d.drawing.tracks[1].ease=="outExpo")
	m.save{path="Content/Result.kmotion"}`, "")
	if w.asset.ID == "" || w.Dirty() {
		t.Fatal("live baseline did not follow save")
	}
	capture := func() []byte {
		t.Helper()
		r, err := h(t.Context(), "capture", json.RawMessage(`{"target":"motion","time":0.5}`))
		if err != nil || len(r.PNG) == 0 {
			t.Fatal(err)
		}
		return r.PNG
	}
	before := capture()
	h = automation.Session("headless", live.Offline, automation.Permissions{}).Handler()
	call(`m.open{path="Content/Result.kmotion"}
	assert(m.sample{time=1}.objects.dot.x==70 and m.inspect().drawing.shapes[1].fill.param=="ink")`, "")
	if !bytes.Equal(before, capture()) {
		t.Fatal("reopened composition pixels changed")
	}

	// Run the attached examples in the guide using Signal and its font assets.
	old := project_file_system.EngineFS
	defer func() { project_file_system.EngineFS = old }()
	project_file_system.EngineFS.EngineFileSystemInterface = os.DirFS("../../..").(project_file_system.EngineFileSystemInterface)
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile("../../../../docs/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	h = automation.Session("editor", live, automation.Permissions{Save: true}).Handler()
	signal, _, _ := strings.Cut(read("examples/automation/motion-content.lua"), "return m.save")
	call(signal+`return m.preview{time=1.5,select="heading"}`, "")
	edits, err = canvasTranslate(w.shape("heading"), list(w.source["tracks"]), matrix.Vec2{0, 6})
	if err != nil || !w.apply(edits...) {
		t.Fatal("artist heading drag", err)
	}
	guide, _, _ := strings.Cut(read("engine/motion_automation.md"), "## Save and edit a composition")
	blocks := strings.Split(guide, "```lua")
	if len(blocks) != 4 {
		t.Fatal("expected patch, review and save")
	}
	example := func(index int) {
		code, _, _ := strings.Cut(blocks[index], "```")
		call(code, "")
	}
	example(1)
	call(`return m.preview{propose=true,time=.5}`, "")
	example(2)
	if err := w.review("accept"); err != nil {
		t.Fatal(err)
	}
	example(3)
	if w.asset.Path != "Content/Motion/Signal.kmotion" || w.Dirty() || w.shape("heading")["y"] != float64(249) {
		t.Fatal("Signal lost artist edits or failed to save")
	}
}
