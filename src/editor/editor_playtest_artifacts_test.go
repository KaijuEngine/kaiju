package editor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/image/font"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine"
)

// Drive the real session dispatch with a synchronous stand-in for the UI
// thread, so this suite does not need a running editor or a graphics device.
type artifactTestAdapter struct {
	automation.Adapter
	live *liveAdapter
}

func (a artifactTestAdapter) read(args session.Args, capture bool) (mcp.Result, error) {
	j, err := a.live.playtestJobs(args, capture)
	if err != nil {
		return mcp.Result{}, err
	}
	return j.read(context.Background(), args, capture)
}
func (a artifactTestAdapter) Invoke(ctx context.Context, name string, args session.Args) (any, error) {
	if name != "playtest.results" {
		return nil, errors.New("unexpected operation")
	}
	r, err := a.read(args, false)
	return r.Data, err
}
func (a artifactTestAdapter) Capture(ctx context.Context, args session.Args) (mcp.Result, error) {
	return a.read(args, true)
}

func TestPlaytestArtifacts(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const dir = "build/playtests/ABC"
	if err := root.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	out, err := root.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	ed := new(Editor)
	ed.ProjectFileSystem().Root = root
	ed.settings.MCP.AllowSave = true
	ed.settings.MCP.AllowBuild = true
	ed.settings.MCP.AllowLaunch = true
	perms := automation.Permissions{Save: true, Build: true, Launch: true}
	live := &liveAdapter{ed: ed, permissions: perms}
	a := artifactTestAdapter{live: live}
	h := automation.Session("editor", a, perms).Handler()
	artifact := &playtestArtifacts{root: root}
	job := buildJob{ID: "ABC", State: "testing", action: ActionEditorRunPlaytest}
	ed.buildJobs.publish(buildJob{ID: "other", State: "succeeded", action: ActionEditorBuild})
	ed.buildJobs.publish(job)
	for _, id := range []any{nil, "", "../ABC", "other", "unknown", "ABC"} {
		if _, err := live.playtestJob(id); err == nil {
			t.Errorf("accepted unavailable job %v", id)
		}
	}
	plan := playtestPlan{name: "default", script: "return true", Width: 1280, Height: 720, TimeoutSeconds: 1}
	fixture := checkpointFixture(t, "west", 17, 240)
	frame := func(data session.Args, name string) []byte {
		b, err := base64.StdEncoding.DecodeString(data["checkpoints"].(session.Args)[name].(session.Args)["png"].(string))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	west := frame(fixture, "west")
	final := frame(checkpointFixture(t, "end", 18, 20), "end")
	result, err := plan.execute(func(_ context.Context, tool string, params json.RawMessage) (mcp.Result, error) {
		if tool == "capture" {
			return mcp.Result{PNG: final}, nil
		}
		return mcp.Result{Data: fixture}, nil
	}, out, artifact)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(playtestReport{Profile: plan.name, Result: result})
	if err != nil {
		t.Fatal(err)
	}
	if err = writeCheckpoint(out, "report.json", raw); err != nil {
		t.Fatal(err)
	}
	artifact.report = sha256.Sum256(raw)
	job.artifacts = artifact
	ed.buildJobs.finish(job, nil)
	const inspect = `{"query":"playtest.results","params":{"jobId":"ABC"}}`
	const finalCapture = `{"target":"playtest","jobId":"ABC"}`
	for _, tc := range []struct {
		tool, in, want string
		image          []byte
	}{
		{"inspect", inspect, `"checkpoints":["west"]`, nil},
		{"execute", `{"script":"local r=kaiju.playtest.results{jobId='ABC'}; assert(r.final and r.checkpoints[1]=='west' and r.report.result.checkpoints.west.state.tick==17); return r.report.profile"}`, `"value":"default"`, nil},
		{"capture", finalCapture, `"width":2`, final},
		{"capture", `{"target":"playtest","jobId":"ABC","checkpoint":"west"}`, `"checkpoint":"west"`, west},
	} {
		r, err := h(t.Context(), tc.tool, json.RawMessage(tc.in))
		data, _ := json.Marshal(r.Data)
		if err != nil || !bytes.Equal(r.PNG, tc.image) || !bytes.Contains(data, []byte(tc.want)) {
			t.Errorf("%s: %s, PNG %d, %v", tc.in, data, len(r.PNG), err)
		}
	}
	const sheet = `{"target":"playtest","jobId":"ABC","checkpoints":["west","@final"],"columns":1}`
	for _, tc := range []struct {
		tool, input string
		w, h        int
	}{
		{"capture", sheet, cellW, 2 * cellH},
		{"execute", `{"script":"local r=kaiju.playtest.results{jobId='ABC'}; assert(r.captures.frames.west.checkpoint=='west'); kaiju.render.capture(r.captures.sheet)"}`, 2 * cellW, cellH},
		{"capture", `{"target":"playtest","jobId":"ABC","checkpoints":["west"],"against":"ABC"}`, 3 * cellW, cellH},
	} {
		r, err := h(t.Context(), tc.tool, json.RawMessage(tc.input))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(r.PNG))
		if err != nil || cfg.Width != tc.w || cfg.Height != tc.h {
			t.Fatal(tc, cfg, err)
		}
		if tc.tool == "capture" && r.Data.(session.Args)["passed"] != true {
			t.Fatal(r.Data)
		}
	}
	// A localized comparison only changes the painted captions.
	const comparison = `{"target":"playtest","jobId":"ABC","checkpoints":["west"],"against":"ABC"}`
	before, err := h(t.Context(), "capture", json.RawMessage(comparison))
	if err != nil {
		t.Fatal(err)
	}
	messages, err := loadEditorMessages(os.DirFS(".."), "", "fr-CA")
	if err != nil {
		t.Fatal(err)
	}
	ed.host = &engine.Host{Messages: messages}
	after, err := h(t.Context(), "capture", json.RawMessage(comparison))
	ed.host = nil
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before.Data, after.Data) || bytes.Equal(before.PNG, after.PNG) {
		t.Fatal("localized captions must change the sheet and preserve comparison metadata")
	}

	for _, bad := range []string{`"checkpoints":[]`, `"checkpoints":["west","west"]`, `"checkpoints":["../west"]`, `"checkpoints":["west"],"against":"other"`, `"checkpoints":["west"],"maxError":0.1`, `"checkpoints":["west"],"columns":5`, `"checkpoints":["west"],"checkpoint":"west"`} {
		if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"playtest","jobId":"ABC",`+bad+`}`)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	// Compare a second retained job against the first. A pixel difference
	// may be tolerated, but a different simulation tick must still fail.
	const second = "build/playtests/SECOND"
	if err := root.MkdirAll(second+"/frames", 0700); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(second+"/frames/west.png", final, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tick      int
		tolerance float64
		pass      bool
	}{
		{17, 0, false}, {17, 1, true}, {18, 1, false},
	} {
		report, err := json.Marshal(playtestReport{Result: checkpointFixture(t, "west", tc.tick, 20)})
		if err != nil {
			t.Fatal(err)
		}
		if err := root.WriteFile(second+"/report.json", report, 0600); err != nil {
			t.Fatal(err)
		}
		ed.buildJobs.finish(buildJob{ID: "SECOND", action: ActionEditorRunPlaytest, artifacts: &playtestArtifacts{
			root: root, report: sha256.Sum256(report), frames: map[string][sha256.Size]byte{"west": sha256.Sum256(final)},
		}}, nil)
		request, _ := json.Marshal(session.Args{"target": "playtest", "jobId": "SECOND", "checkpoints": []string{"west"}, "against": "ABC", "maxError": tc.tolerance})
		r, err := h(t.Context(), "capture", request)
		if err != nil {
			t.Fatal(err)
		}
		meta := r.Data.(session.Args)
		f := meta["frames"].([]session.Args)[0]
		if meta["passed"] != tc.pass || f["changedPixels"] != 1 || f["stateMatch"] != (tc.tick == 17) {
			t.Fatal(meta)
		}
	}
	if err := out.WriteFile("frames/extra.png", final, 0600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{`"checkpoint":"../final"`, `"checkpoint":""`, `"checkpoint":null`, `"checkpoint":"West"`, `"checkpoint":"extra"`, `"width":64`, `"path":"game.log"`} {
		input := `{"target":"playtest","jobId":"ABC",` + arg + `}`
		if _, err := h(t.Context(), "capture", json.RawMessage(input)); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
	ed.settings.MCP.AllowLaunch = false
	for tool, input := range map[string]string{"inspect": inspect, "capture": finalCapture} {
		if _, err := h(t.Context(), tool, json.RawMessage(input)); err == nil || !strings.Contains(err.Error(), "permission") {
			t.Errorf("revocation %s: %v", tool, err)
		}
	}
	ed.settings.MCP.AllowLaunch = true
	ed.ProjectFileSystem().Root = out
	if _, err := live.playtestJob("ABC"); err == nil {
		t.Fatal("read another project's playtest")
	}
	ed.ProjectFileSystem().Root = root
	if err := out.WriteFile("final.png", west, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := h(t.Context(), "capture", json.RawMessage(sheet)); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatal("accepted altered frame in sheet", err)
	}
	if err := out.WriteFile("report.json", []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for tool, input := range map[string]string{"inspect": inspect, "capture": finalCapture} {
		if _, err := h(t.Context(), tool, json.RawMessage(input)); err == nil || !strings.Contains(err.Error(), "changed") {
			t.Errorf("changed artifact %s: %v", tool, err)
		}
	}
}

func TestPlaytestFailedJobWithoutFrames(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const dir = "build/playtests/failed"
	if err := root.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"error":"compile failed"}`)
	if err := root.WriteFile(dir+"/report.json", raw, 0600); err != nil {
		t.Fatal(err)
	}
	job := buildJob{ID: "failed", State: "failed", artifacts: &playtestArtifacts{root: root, report: sha256.Sum256(raw)}}
	args := session.Args{"jobId": "failed"}
	r, err := job.readPlaytest(args, false)
	data, _ := json.Marshal(r.Data)
	if err != nil || !bytes.Contains(data, []byte(`"checkpoints":[]`)) || !bytes.Contains(data, []byte(`"final":false`)) || !bytes.Contains(data, raw) {
		t.Fatal(string(data), err)
	}
	if _, err := job.readPlaytest(args, true); err == nil {
		t.Fatal("no image should be available")
	}
}

func TestLocalizedPlaytestSheetFont(t *testing.T) {
	m, err := loadEditorMessages(os.DirFS(".."), "", "de")
	if err != nil {
		t.Fatal(err)
	}
	face, err := playtestSheetFace(m)
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	for _, r := range "ÁÉÈÎÑÇßüãõ" {
		if _, ok := face.GlyphAdvance(r); !ok {
			t.Errorf("missing report glyph %q", r)
		}
	}
	caption := sheetCaption(face, strings.Repeat("Référence – Änderungsprüfung ", 7))
	if !utf8.ValidString(caption) || !strings.HasSuffix(caption, "...") || font.MeasureString(face, caption).Ceil() > cellW-12 {
		t.Fatalf("invalid or overflowing caption %q", caption)
	}
}
