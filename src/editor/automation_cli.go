package editor

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/project"
)

// AutomationUsage includes automation in the editor's top-level -h / --help.
// Keep the ordinary engine launcher flags discoverable as well.
func AutomationUsage() {
	fmt.Fprint(flag.CommandLine.Output(), `Kaiju editor

  guide                             Print the offline Lua and MCP guide as Markdown
  help [query]                      Search the Lua API and examples as JSON
  extension --help                  Show Lua extension authoring, testing and install commands
  inspect session --project DIR     Show the session mode and capabilities
  inspect stage.summary --attach    Read the open editor using KAIJU_MCP_TOKEN
  validate --project DIR            Report authoring issues as JSON and fail if invalid
  eval "return kaiju.session()" --project DIR
  run FILE.lua --project DIR [--out preview.png]
  render --project DIR --stage NAME --out image.png
  render --project DIR --ui Content/Menu.kui --width 960 --height 540 --dpr 2 --out menu.png
  render --project DIR --ui Content/Menu.kui --scenario Normal --image diff --out diff.png
  render --project DIR --effect Content/Fire.vfx --out clip.mp4 --frames 48 --fps 24
  mcp --project DIR                 Serve a headless project over stdio
  mcp --attach                      Bridge stdio to an authenticated local editor
  inspect game.state --attach --port PORT --job ID
                                    Connect to a game launched by editor MCP
  test FILE.lua --project DIR       Run Lua assertions (--launch builds and runs a game)
  build --project DIR               Build and package a game
  build --project DIR --target web  Export a WebGPU game to build/web

Headless edits expire on exit. Saving requires --allow-save and a script save call.
Use COMMAND --help for flags. Without a command Kaiju opens the editor.

Launch flags
`)
	flag.PrintDefaults()
}

// AutomationCLI is called by both embedded and raw-source entry points before
// bootstrap initializes a window, audio, rendering or game code.
func AutomationCLI(args []string) (bool, error) {
	if len(args) == 0 {
		return false, nil
	}
	switch args[0] {
	case "production-worker":
		return true, automation.RunProductionWorker()
	case "extension":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		return true, runExtensionCLI(ctx, args[1:], os.Stdout)
	case "guide", "run", "eval", "mcp", "inspect", "help", "test", "build", "render", "validate":
		return true, runAutomationCLI(args[0], args[1:], os.Stdin, os.Stdout)
	}
	return false, nil
}

func runAutomationCLI(cmd string, args []string, in io.Reader, out io.Writer) error {
	if cmd == "guide" {
		if len(args) != 0 && !(len(args) == 1 && (args[0] == "--help" || args[0] == "-h")) {
			return errors.New("guide takes no arguments")
		}
		_, err := io.WriteString(out, project.AgentGuide())
		return err
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	checks := checkpointFlags(fs)
	launch := fs.Bool("launch", false, "build and launch an instrumented game for this command")
	root := fs.String("project", ".", "project directory")
	paramJSON := fs.String("params", "", "JSON object for inspect, UI render data or kaiju.params() in scripts")
	selector := fs.String("stage", "", "stage name or ID")
	attach := fs.Bool("attach", false, "connect to a running Kaiju MCP session")
	port := fs.Int("port", editor_settings.DefaultMCPPort, "localhost MCP port")
	job := fs.String("job", "", "attach to an editor-launched game by job ID and port using the editor key")
	transport := fs.String("transport", "stdio", "stdio or http")
	save := fs.Bool("allow-save", false, "permit stage, UI and VFX saves and asset imports")
	release := fs.Bool("release", false, "package a release build")
	instrument := fs.Bool("ai-driver", false, "include game MCP in a development build")
	target := fs.String("target", "", "desktop or web for build. For render use editor, viewport, ui, studio, vfx, game or a headless pass such as production, geometry or material")
	effect := fs.String("effect", "", "headless VFX source under Content/ to capture")
	uiPath := fs.String("ui", "", "render a .kui source under Content/ with optional --params binding data")
	scenario := fs.String("scenario", "", "name of a pinned UI scenario to replay with --ui")
	uiImage := fs.String("image", "", "UI scenario image: actual, baseline or diff")
	dpr := fs.Float64("dpr", 1, "UI capture pixels per logical pixel (0.5..4)")
	frames := fs.Int("frames", 0, "number of VFX frames for a short MP4 (1..300)")
	fps := fs.Int("fps", 24, "VFX clip frames per second (1..60)")
	width := fs.Int("width", 960, "offscreen preview width")
	height := fs.Int("height", 540, "offscreen preview height")
	clipTime := fs.Float64("time", -1, "sample UI, VFX or headless transform timelines at this time in seconds")
	camera := fs.String("camera", "", "offscreen camera name or id")
	path := fs.String("out", "", "output PNG or new VFX MP4 path")
	var arg string
	if len(args) > 0 && args[0] != "-h" && !strings.HasPrefix(args[0], "--") {
		arg = args[0]
		args = args[1:]
	}
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if err := checks.validate(cmd, *attach || *launch); err != nil {
		return err
	}
	if fs.NArg() == 1 && arg == "" {
		arg = fs.Arg(0)
	} else if fs.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	validate := cmd == "validate"
	if validate {
		if arg != "" || *launch || *save || *job != "" || *paramJSON != "" || *release || *path != "" {
			return errors.New("validate requires a project or editor connection and is read-only")
		}
		cmd, arg = "inspect", "project.validate"
	}
	if *port < 1 || *port > 65535 {
		return errors.New("invalid port")
	}
	if *launch && (*attach || *release || *save || cmd == "build") {
		return errors.New("--launch requires a standalone debug session")
	}
	hasTime, hasDPR, hasSize, video, hasPort := false, false, false, false, false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			hasPort = true
		}
		if f.Name == "width" || f.Name == "height" {
			hasSize = true
		}
		if f.Name == "time" {
			hasTime = true
		}
		if f.Name == "dpr" {
			hasDPR = true
		}
		if f.Name == "frames" || f.Name == "fps" {
			video = true
		}
	})
	if *job != "" && (!*attach || !hasPort) {
		return errors.New("--job requires --attach and the game's --port")
	}
	if *effect != "" {
		if *attach || *launch || cmd != "render" || (*target != "" && *target != "vfx") {
			return errors.New("--effect requires headless render with target vfx")
		}
		*target = "vfx"
	}
	if *uiPath != "" {
		if *launch || cmd != "render" || (*target != "" && *target != "ui") {
			return errors.New("--ui requires render with target ui")
		}
		*target = "ui"
	}
	if *scenario != "" || *uiImage != "" {
		if *scenario == "" || *uiPath == "" || *path == "" {
			return errors.New("--scenario requires render --ui PATH --scenario NAME --out PNG")
		}
		if hasSize || hasDPR || hasTime || *paramJSON != "" || *camera != "" {
			return errors.New("a pinned scenario owns its view, data and time")
		}
		if *uiImage != "" && *uiImage != "actual" && *uiImage != "baseline" && *uiImage != "diff" {
			return errors.New("choose --image actual, baseline or diff")
		}
	}
	if hasDPR && (*target != "ui" || *launch || *path == "" || !(*dpr >= .5 && *dpr <= 4)) {
		return errors.New("--dpr requires UI capture via --out and a value between 0.5 and 4")
	}
	if hasTime && (*attach && *target != "vfx" && *target != "ui" || *launch || *path == "" || !(*clipTime >= 0 && *clipTime <= 86400)) {
		return errors.New("--time requires headless or attached VFX/UI output via --out and 0 to 86400 seconds")
	}
	mp4 := strings.HasSuffix(strings.ToLower(*path), ".mp4")
	if (video || mp4) && (!mp4 || cmd != "render" || *target != "vfx" || *launch || !*attach && *effect == "") {
		return errors.New("VFX clips require render --effect Content/Name.vfx or render --attach --target vfx, with --frames N --out file.mp4")
	}
	var options session.Args
	if *paramJSON != "" {
		if cmd != "inspect" && cmd != "run" && cmd != "eval" && cmd != "test" && !(cmd == "render" && *target == "ui") {
			return errors.New("--params requires inspect, run, eval, test or UI render")
		}
		if json.Unmarshal([]byte(*paramJSON), &options) != nil || options == nil {
			return errors.New("expected a JSON object for --params")
		}
	}
	switch cmd {
	case "build", "mcp", "render":
		if arg != "" {
			return fmt.Errorf("%s takes flags only", cmd)
		}
		if cmd == "render" && *path == "" {
			return errors.New("render requires --out <image.png>")
		}
	case "run", "test", "eval":
		if arg == "" {
			return errors.New("a Lua script or expression is required")
		}
		if cmd != "eval" {
			data, err := os.ReadFile(arg)
			if err != nil {
				return err
			}
			arg = string(data)
		}
	}
	if *transport != "stdio" && (cmd != "mcp" || *transport != "http") {
		return errors.New("use --transport http with mcp or choose stdio")
	}
	if *transport == "http" && strings.TrimSpace(os.Getenv("KAIJU_MCP_TOKEN")) == "" {
		return errors.New("KAIJU_MCP_TOKEN is required for HTTP")
	}
	if cmd == "build" {
		if *attach {
			return errors.New("build expects a project directory")
		}
		if *release && *instrument {
			return errors.New("instrumentation is for development builds only")
		}
		if *target == "web" {
			if *instrument {
				return errors.New("web builds do not support --ai-driver")
			}
			return buildTarget(*root, true, false, nil, true)
		}
		if *target != "" && *target != "desktop" {
			return errors.New("build target must be desktop or web")
		}
		return buildProject(*root, *release, *instrument, nil)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	token := os.Getenv("KAIJU_MCP_TOKEN")
	var h mcp.Handler
	if *launch {
		game, err := launchAutomationGame(ctx, *root, *selector)
		if err != nil {
			return err
		}
		defer game.Close()
		h = game.Handler
	} else if *attach {
		if token == "" {
			return errors.New("set KAIJU_MCP_TOKEN to the server's key")
		}
		if *transport != "stdio" || *save {
			return errors.New("attachment uses stdio and the server's permissions")
		}
		if *job != "" {
			token = gameJobToken(token, *job)
		}
		h = mcp.Client(fmt.Sprintf("http://127.0.0.1:%d/mcp", *port), token)
		if *job == "" {
			h = resumePluginStatus(h)
		}
	} else {
		var adapter automation.Adapter
		if cmd != "help" {
			d, err := authoring.Open(*root, *selector)
			if err != nil {
				return err
			}
			defer d.Close()
			adapter = &automation.Offline{Current: d, OneShot: cmd != "mcp"}
		}
		s := automation.Session("headless", adapter, automation.Permissions{Save: *save})
		defer s.Shutdown()
		if offline, ok := adapter.(*automation.Offline); ok {
			s.Metadata = offlineMetadata(offline, *save)
		}
		s.Tools = projectToolbox(ctx, *root, os.Stderr)
		h = s.Handler()
	}
	if mp4 {
		clip := effectClip{width: *width, height: *height, frames: *frames, fps: *fps, start: max(0, *clipTime), path: *path, source: *effect}
		if err := clip.export(ctx, h); err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(session.Args{"target": "vfx", "frames": *frames, "fps": *fps, "path": *path})
	}
	var params = session.Args{}
	captureOptions := session.Args{}
	if *effect != "" {
		captureOptions["path"] = *effect
	}
	if *uiPath != "" {
		captureOptions["path"] = *uiPath
	}
	if hasDPR {
		captureOptions["dpr"] = *dpr
	}
	if cmd == "render" && *target == "ui" && options != nil {
		captureOptions["data"] = options
		options = nil
	}
	if hasTime {
		captureOptions["time"] = *clipTime
	}
	if *target != "" {
		captureOptions["target"] = *target
	}
	if *scenario != "" {
		captureOptions["scenario"], captureOptions["image"] = *scenario, *uiImage
	} else if (!*attach || *target == "ui") && !*launch {
		captureOptions["width"] = *width
		captureOptions["height"] = *height
		if *camera != "" {
			captureOptions["camera"] = *camera
		}
	}
	switch cmd {
	case "mcp":
		switch *transport {
		case "stdio":
			return mcp.ServeStdio(ctx, in, out, h)
		case "http":
			server, err := session.Listen(ctx, *port, token, h)
			if err != nil {
				return err
			}
			defer server.Close()
			fmt.Fprintln(os.Stderr, "Kaiju MCP listening at http://"+server.Addr+"/mcp")
			<-ctx.Done()
			return nil
		default:
			return errors.New("choose stdio or http")
		}
	case "inspect", "help":
		params["query"] = arg

	case "render":
		cmd = "capture"
		params = captureOptions
	case "run", "test", "eval":
		if *path != "" {
			params["capture"] = captureOptions
		}
		cmd = "execute"
		params["script"] = arg
	}
	if options != nil {
		params["params"] = options
	}
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}
	r, err := h(ctx, cmd, data)
	if err != nil {
		return err
	}
	if validate {
		// The attached client decodes JSON while offline handlers return Go structs.
		raw, err := json.Marshal(r.Data)
		if err != nil {
			return err
		}
		var envelope struct{ Result *authoring.ValidationReport }
		if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Result == nil {
			return errors.New("missing authoring validation report")
		}
		if err := json.NewEncoder(out).Encode(envelope.Result); err != nil {
			return err
		}
		if !envelope.Result.Valid {
			return fmt.Errorf("authoring validation failed with %d issues", len(envelope.Result.Issues))
		}
		return nil
	}
	if err := checks.process(r.Data); err != nil {
		return err
	}
	if cmd == "capture" || cmd == "execute" && *path != "" {
		if len(r.PNG) == 0 {
			return errors.New("no image returned")
		}
		if err := os.WriteFile(*path, r.PNG, 0600); err != nil {
			return err
		}
	}
	return json.NewEncoder(out).Encode(r.Data)
}

func buildProject(root string, release, instrument bool, start func(string) error) error {
	return buildTarget(root, release, instrument, start, false)
}

func buildTarget(root string, release, instrument bool, start func(string) error, web bool) error {
	unlock, err := authoring.AcquireEditorLock(root)
	if err != nil {
		return err
	}
	defer unlock()
	var p project.Project
	if err := p.Open(root); err != nil {
		return err
	}
	defer p.FileSystem().Close()
	if p.Settings.EntryPointStage == "" {
		return errors.New("configure an entry point stage before building")
	}
	if web {
		_, err := p.BuildWeb(&editor_embedded_content.EditorContent{Pfs: p.FileSystem()})
		return err
	}
	var tags []string
	if !release {
		tags = append(tags, "debug")
	}
	if instrument {
		tags = append(tags, "ai_driver")
	}
	return p.BuildDesktop(&editor_embedded_content.EditorContent{Pfs: p.FileSystem()}, start, tags...)
}
