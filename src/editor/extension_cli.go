package editor

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/project/project_file_system"
)

const extensionUsage = `kaiju extension new <directory> [--id org.example.tool] [--name "Tool"]
kaiju extension validate [directory]
kaiju extension test [directory] [--project <path>] [--stage <name>]
kaiju extension preview [directory] [--params <json>] [--out preview.png] [--project <path>] [--stage <name>]
kaiju extension install <directory-or-github-url> [--project <path>]
kaiju extension api [--format json|lua|md]`

func runExtensionCLI(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		_, err := fmt.Fprintln(out, extensionUsage)
		return err
	}
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet("extension "+cmd, flag.ContinueOnError)
	var id, name, project, stage, params, image, format string
	switch cmd {
	case "new":
		fs.StringVar(&id, "id", "", "unique lowercase dotted ID")
		fs.StringVar(&name, "name", "", "tool name")
	case "api":
		fs.StringVar(&format, "format", "json", "json, lua or md")
	case "validate":
	case "install":
		fs.StringVar(&project, "project", ".", "project to install into")
	case "preview", "test":
		fs.StringVar(&project, "project", "", "load a read-only project snapshot")
		fs.StringVar(&stage, "stage", "", "project stage name or ID")
		if cmd == "preview" {
			fs.StringVar(&params, "params", "{}", "JSON object of tool parameters")
			fs.StringVar(&image, "out", "", "write a Vulkan geometry preview PNG")
		}
	default:
		return fmt.Errorf("unknown extension command %q\n%s", cmd, extensionUsage)
	}
	var path string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		path, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() == 1 && path == "" {
		path = fs.Arg(0)
	} else if fs.NArg() != 0 {
		return errors.New("expected a single extension path")
	}
	if cmd == "api" {
		if path != "" {
			return errors.New("extension api writes to stdout and takes flags only")
		}
		files, err := automation.ExtensionAPI()
		if err != nil {
			return err
		}
		key := map[string]string{"json": "kaiju-api.json", "md": "kaiju-api.md", "lua": "kaiju.d.lua"}[format]
		if key == "" {
			return errors.New("choose --format json, lua or md")
		}
		_, err = out.Write(files[key])
		return err
	}
	if path == "" {
		if cmd == "new" || cmd == "install" {
			return errors.New("expected an extension directory or source")
		}
		path = "."
	}
	if stage != "" && project == "" {
		return errors.New("--stage requires --project")
	}
	enc := json.NewEncoder(out)
	switch cmd {
	case "new":
		ext, err := editor_plugin.ScaffoldLuaExtension(ctx, path, id, name, "")
		if err != nil {
			return err
		}
		return enc.Encode(ext)
	case "install":
		if _, err := os.Stat(filepath.Join(project, project_file_system.ProjectConfigFile)); err != nil {
			return fmt.Errorf("choose a Kaiju project with --project: %w", err)
		}
		ext, err := editor_plugin.InstallProjectLua(ctx, project, path)
		if err != nil {
			return err
		}
		return enc.Encode(ext)
	}

	ext, err := editor_plugin.ReadLuaExtension(path)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	prepared, err := session.PrepareExtension(ctx, ext.ID, ext.Source)
	if err != nil {
		return fmt.Errorf("%s: %w", ext.Entry, err)
	}
	if cmd == "validate" {
		return enc.Encode(session.Args{"extension": ext, "command": prepared.Command()})
	}

	doc := &authoring.Document{Name: "Main"}
	if project != "" {
		doc, err = authoring.Open(project, stage)
		if err != nil {
			return err
		}
		defer doc.Close()
	}
	if cmd == "test" {
		return testExtension(ctx, enc, path, doc, prepared)
	}

	var values session.Args
	if json.Unmarshal([]byte(params), &values) != nil || values == nil {
		return errors.New("expected a JSON object for --params")
	}
	script, err := prepared.Info().Invocation(values)
	if err != nil {
		return err
	}
	req := session.Args{"script": script}
	if image != "" {
		req["capture"] = session.Args{"target": "geometry"}
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return err
	}
	result, err := extensionSession(doc, prepared).Handler()(ctx, "execute", raw)
	if err != nil {
		return err
	}
	if image != "" {
		if len(result.PNG) == 0 {
			return errors.New("no preview image returned")
		}
		if err := os.WriteFile(image, result.PNG, 0o600); err != nil {
			return err
		}
	}
	return enc.Encode(result.Data)
}

// Each test starts from the same snapshot, with its own history, toolbox and
// draft store. Never give extension tests save privileges or ambient plugins.
func extensionSession(doc *authoring.Document, prepared *session.PreparedExtension) session.Session {
	s := automation.Session("headless", &automation.Offline{Current: doc.Clone()}, automation.Permissions{})
	s.Tools = &session.Toolbox{}
	s.Tools.InstallExtension(prepared)
	return s
}

func testExtension(ctx context.Context, enc *json.Encoder, path string, doc *authoring.Document, prepared *session.PreparedExtension) error {
	dir, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), "tests")
	if err != nil {
		return fmt.Errorf("expected tests/*.lua: %w", err)
	}
	var failures []error
	var results []session.Args
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".lua" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		file := filepath.Join("tests", entry.Name())
		s := extensionSession(doc, prepared)
		s.Capture = nil
		s.Capabilities = slices.DeleteFunc(s.Capabilities, func(c string) bool { return c == "capture" })
		res, err := runExtensionTest(ctx, dir, file, s)
		row := session.Args{"file": file, "passed": err == nil}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", file, err))
			row["error"] = err.Error()
		} else {
			row["output"] = res["output"]
		}
		results = append(results, row)
	}
	if len(results) == 0 {
		return errors.New("no tests/*.lua found")
	}
	if err := enc.Encode(session.Args{"tests": results, "passed": len(results) - len(failures), "failed": len(failures)}); err != nil {
		return err
	}
	return errors.Join(failures...)
}

func runExtensionTest(ctx context.Context, dir *os.Root, file string, s session.Session) (session.Args, error) {
	info, err := dir.Stat(file)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, errors.New("test must be a regular Lua file up to 1 MiB")
	}
	data, err := dir.ReadFile(file)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(session.Args{"script": string(data)})
	if err != nil {
		return nil, err
	}
	r, err := s.Handler()(ctx, "execute", raw)
	if err != nil {
		return nil, err
	}
	return r.Data.(session.Args), nil
}

// Standalone automation sees the project's verified, locally enabled pins.
// A broken neighbor must not prevent unrelated scripts or a repair from running.
func projectToolbox(ctx context.Context, root string, diagnostics io.Writer) *session.Toolbox {
	tools := &session.Toolbox{}
	exts, err := editor_plugin.ProjectLuaExtensions(root)
	if err != nil {
		fmt.Fprintln(diagnostics, "Project extensions:", err)
	}
	for _, ext := range exts {
		if !ext.Enabled {
			continue
		}
		p, err := session.PrepareExtension(ctx, ext.ID, ext.Source)
		if err != nil {
			fmt.Fprintln(diagnostics, ext.ID, err)
			continue
		}
		tools.InstallExtension(p)
	}
	return tools
}
