package editor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	displayproject "kaijuengine.com/editor/project"
	"kaijuengine.com/engine/aidriver"
)

// A standalone Lua file is a complete profile. A matching JSON sidecar
// optionally sets the stage, window size, tick rate and assertion parameters.
type playtestPlan struct {
	Preset         string       `json:"preset,omitempty"`
	Stage          string       `json:"stage"`
	Width          int          `json:"width"`
	Height         int          `json:"height"`
	TimeoutSeconds int          `json:"timeoutSeconds"`
	FixedHz        int          `json:"fixedHz,omitempty"`
	Params         session.Args `json:"params,omitempty"`
	name, script   string
	devicePreview  bool
}

func playtestNames(root *os.Root) ([]string, error) {
	if root == nil {
		return nil, errors.New("open a project first")
	}
	files, err := fs.ReadDir(root.FS(), "Playtest")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var names []string
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".lua"); ok && f.Type().IsRegular() && aidriver.ValidCheckpointName(name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil, errors.New("add a route such as Playtest/default.lua to this project first")
	}
	return names, nil
}

func validatePlaytestTimeout(seconds int) error {
	if seconds < 1 || seconds > aidriver.MaxPlaytestSeconds {
		return fmt.Errorf("playtest timeoutSeconds must be 1..%d", aidriver.MaxPlaytestSeconds)
	}
	return nil
}

func loadPlaytest(root *os.Root, name string) (*playtestPlan, error) {
	names, err := playtestNames(root)
	if err != nil {
		return nil, err
	}
	if name == "" {
		switch {
		case slices.Contains(names, "default"):
			name = "default"
		case len(names) == 1:
			name = names[0]
		default:
			return nil, fmt.Errorf("choose a playtest profile from %s", strings.Join(names, ", "))
		}
	}
	if !slices.Contains(names, name) {
		return nil, fmt.Errorf("unknown playtest profile %q", name)
	}
	dir, err := root.OpenRoot("Playtest")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	cfg := &playtestPlan{name: name, Stage: "current", Width: 1280, Height: 720, TimeoutSeconds: 30}
	var supplied map[string]json.RawMessage
	b, err := readCheckpoint(dir, name+".json", 64<<10)
	if err == nil {
		_ = json.Unmarshal(b, &supplied)
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(cfg); err != nil {
			return nil, fmt.Errorf("Playtest/%s.json: %w", name, err)
		}
		if dec.Decode(new(any)) != io.EOF || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
			return nil, errors.New("expected one playtest configuration object")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	cfg.devicePreview = cfg.Preset != "" || supplied["width"] != nil || supplied["height"] != nil
	if supplied["width"] == nil && supplied["height"] == nil {
		cfg.Width, cfg.Height, err = displayproject.SavedPreview(root, cfg.Preset, cfg.Width, cfg.Height)
		if err != nil {
			return nil, err
		}
	}
	if err := validatePlaytestTimeout(cfg.TimeoutSeconds); err != nil {
		return nil, err
	}
	if cfg.Width < 64 || cfg.Width > 4096 || cfg.Height < 64 || cfg.Height > 4096 || cfg.FixedHz < 0 || cfg.FixedHz > 240 || cfg.Stage == "" {
		return nil, errors.New("playtest requires width and height 64..4096, fixedHz 0..240 and stage current, entry or a saved ID")
	}
	source, err := readCheckpoint(dir, name+".lua", 1<<20)
	if err != nil {
		return nil, err
	}
	cfg.script = strings.TrimPrefix(string(source), "\uFEFF")
	if strings.TrimSpace(cfg.script) == "" {
		return nil, errors.New("empty playtest route")
	}
	return cfg, nil
}

// RunPlaytest is also available from the palette and MCP. Refresh the list
// when opening the menu, so adding a route never requires a project reload.
func (ed *Editor) RunPlaytest() {
	run := func(name string) {
		result := ed.Actions().Run(editor_action.Request{ID: ActionEditorRunPlaytest, Source: editor_action.SourceMenu, Params: buildActionArgs{Profile: name}})
		if !result.OK {
			slog.Error("cannot run playtest", "error", result.Error)
		}
	}
	names, err := playtestNames(ed.ProjectFileSystem().Root)
	if err != nil {
		slog.Error("cannot run playtest", "error", err)
		return
	}
	if len(names) == 1 {
		run(names[0])
		return
	}
	var opts []context_menu.ContextMenuOption
	for _, name := range names {
		opts = append(opts, context_menu.ContextMenuOption{Label: name, Call: func() { run(name) }})
	}
	ed.BlurInterface()
	if _, err := context_menu.Show(ed.host, opts, ed.host.Window.Cursor.ScreenPosition(), ed.FocusInterface); err != nil {
		slog.Error("cannot list playtests", "error", err)
	}
}

// Both game streams write concurrently. Bound memory even if a game logs every frame.
type playtestLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *playtestLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf.Write(p[:min(len(p), (1<<20)-l.buf.Len())])
	return len(p), nil
}
func (l *playtestLog) snapshot() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return bytes.Clone(l.buf.Bytes())
}

type playtestReport struct {
	Profile    string        `json:"profile"`
	Settings   *playtestPlan `json:"settings"`
	Revision   string        `json:"revision"`
	Stage      string        `json:"stage"`
	BuildMS    int64         `json:"buildMS"`
	DurationMS int64         `json:"durationMS"`
	Result     any           `json:"result,omitempty"`
	Error      string        `json:"error,omitempty"`
}

func (ed *Editor) runPlaytest(job *buildJob, token string) error {
	plan := job.playtest
	fs := ed.ProjectFileSystem()
	const base = "build/playtests"
	if err := fs.MkdirAll(base, 0755); err != nil {
		return err
	}
	dir := base + "/" + job.ID
	if err := fs.Mkdir(dir, 0700); err != nil {
		return err
	}
	out, err := fs.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer out.Close()
	start := time.Now()
	report := playtestReport{Profile: job.Profile, Settings: plan, Stage: job.Stage}
	artifacts := &playtestArtifacts{root: fs.Root}
	var log playtestLog
	var game *automationGame
	// Launch the exact verified executable while the build lock is held.
	// Release the lock before sending inputs and collecting frames.
	launch := func(path string) error {
		report.BuildMS = time.Since(start).Milliseconds()
		job.State = "launching"
		ed.buildJobs.publish(*job)
		cmd := exec.Command(path, "-startStage="+job.Stage)
		cmd.Dir = fs.Name()
		cmd.Env = append(cmd.Environ(), "AI_DRIVER_PAUSED=1", "AI_DRIVER_SCRIPTED_INPUT=1",
			fmt.Sprintf("AI_DRIVER_FIXED_HZ=%d", plan.FixedHz),
			fmt.Sprintf("AI_DRIVER_TIMEOUT_SECONDS=%d", plan.TimeoutSeconds))
		cmd.Stderr = &log
		var launchErr error
		game, launchErr = startInstrumentedGame(context.Background(), cmd, token)
		return launchErr
	}
	build, err := ed.project.BuildStageResult(ed.host.AssetDatabase(), job.Stage, launch, "debug", "ai_driver")
	job.Revision, job.Executable = build.Revision, build.Executable
	report.Revision = build.Revision
	if err == nil {
		job.State = "testing"
		job.PID = game.cmd.Process.Pid
		ed.buildJobs.publish(*job)
		report.Result, err = plan.execute(game.Handler, out, artifacts)
		err = errors.Join(err, game.Close())
	} else if report.BuildMS == 0 {
		report.BuildMS = time.Since(start).Milliseconds()
	}
	job.DurationMS = time.Since(start).Milliseconds()
	report.DurationMS = job.DurationMS
	if err != nil {
		report.Error = err.Error()
	}
	raw, marshalErr := json.MarshalIndent(report, "", "  ")
	if marshalErr != nil {
		return errors.Join(err, marshalErr)
	}
	if writeErr := writeCheckpoint(out, "report.json", raw); writeErr != nil {
		return errors.Join(err, writeErr)
	}
	job.Report = dir + "/report.json"
	artifacts.report = sha256.Sum256(raw)
	job.artifacts = artifacts
	err = errors.Join(err, writeCheckpoint(out, "game.log", log.snapshot()))
	if err == nil {
		slog.Info("playtest passed", "profile", job.Profile, "report", job.Report, "ms", job.DurationMS)
	}
	return err
}

func (p *playtestPlan) execute(call mcp.Handler, out *os.Root, artifacts *playtestArtifacts) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.TimeoutSeconds)*time.Second)
	defer cancel()
	setup := fmt.Sprintf("local g=kaiju.game local s=g.pause() g.resize{width=%d,height=%d,preview=%t}", p.Width, p.Height, p.devicePreview)
	if p.FixedHz > 0 {
		setup += fmt.Sprintf(" assert(math.abs(s.step-1/%d)<0.000001,'unexpected fixed step, check game SDK')", p.FixedHz)
	}
	init, _ := json.Marshal(session.Args{"script": setup})
	_, err := call(ctx, "execute", init)
	var res mcp.Result
	if err == nil {
		args := session.Args{"script": p.script}
		if p.Params != nil {
			args["params"] = p.Params
		}
		script, _ := json.Marshal(args)
		res, err = call(ctx, "execute", script)
	}
	// Use a separate deadline to allow a final frame even after an assertion
	// or a timed-out route. Only this job's child can be closed by our caller.
	frameCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	frame, frameErr := call(frameCtx, "capture", json.RawMessage(`{"target":"window","settle":1}`))
	if frameErr == nil {
		if len(frame.PNG) == 0 {
			frameErr = errors.New("game returned no final image")
		} else if frameErr = writeCheckpoint(out, "final.png", frame.PNG); frameErr == nil {
			artifacts.final = sha256.Sum256(frame.PNG)
		}
	}
	if data, ok := res.Data.(session.Args); ok && data["checkpoints"] != nil {
		// Never replace artist baselines. Every job owns a fresh subdirectory.
		if mkErr := out.Mkdir("frames", 0700); mkErr != nil {
			return nil, errors.Join(err, frameErr, mkErr)
		}
		artifacts.frames = make(map[string][sha256.Size]byte)
		checks := checkpointOptions{update: true, onSaved: func(name string, img []byte) {
			artifacts.frames[name] = sha256.Sum256(img)
		}}
		if checkErr := checks.processRoot(out, "frames", res.Data); checkErr != nil {
			return nil, errors.Join(err, frameErr, checkErr)
		}
	}
	return res.Data, errors.Join(err, frameErr)
}
