/******************************************************************************/
/* project_file_system_code.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project_file_system

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/platform/profiler/tracing"
)

const srcGitignoreFileData = `# Binaries for programs and plugins
*.exe
*.exe~
*.dll
*.so
*.dylib
*__debug*
*.exe*

# Test binary, built with "go test -c"
*.test

# Code coverage profiles and other test artifacts
*.out
coverage.*
*.coverprofile
profile.cov

# env file
.env

# Editor/IDE
# .idea/
# .vscode/

# Trace files
heap.prof
trace.out

# Kaiju editor cache
/.kaiju/
/build/ios/

# Machine-local workspace and generated game configuration
/go.work
/go.work.sum
/src/kaiju_config.gen.go
`

const srcModFileData = `module game

go %s
`

const srcGameHostFileData = `package game_host

import (
	_ "embed"
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/platform/hid"
)

//go:embed input_actions.json
var inputActions []byte

type GameHost struct {
	// Developer should fill in structure and NewGameHost as needed
}

func NewGameHost(host *engine.Host) *GameHost {
	config, err := hid.ParseActionConfig(inputActions)
	if err == nil {
		host.Input, err = hid.NewActionMap(config)
	}
	if err != nil {
		slog.Error("invalid game_host/input_actions.json", "error", err)
		host.Close()
	}
	return &GameHost{}
}

func (g *GameHost) MainLoaded(host *engine.Host, mainStage stages.LoadResult) {
	// Define actions in Settings â†’ Input actions, save and rebuild.
	// Read host.Input.Pressed(name), Held(name) or Value(name) in a gameplay update.
}`

const srcGameFileData = `package main

import (
	"game/game_host"
	"kaijuengine.com/bootstrap"
	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/klib"
	"kaijuengine.com/engine/stages"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
)

type Game struct{}

func (Game) PluginRegistry() []reflect.Type { return []reflect.Type{} }

func (Game) ContentDatabase() (assets.Database, error) {
	if klib.IsMobile() {
		return assets.NewArchiveDatabase("game.dat", []byte(build.ArchiveEncryptionKey))
	}
	if build.Debug {
		return assets.NewDebugContentDatabase()
	}
	p, err := os.Executable()
	if err == nil {
		pDir := filepath.Dir(p)
		dat := filepath.Join(pDir, "game.dat")
		if _, err := os.Stat(dat); err != nil {
			if _, err := os.Stat(filepath.Join(pDir, "../src/go.mod")); err == nil {
				if _, err := os.Stat(filepath.Join(pDir, "../build/game.dat")); err == nil {
					dat = filepath.Join(pDir, "../build/game.dat")
				}
			}
		}
		return assets.NewArchiveDatabase(dat, []byte(build.ArchiveEncryptionKey))
	} else {
		return assets.NewArchiveDatabase("game.dat", []byte(build.ArchiveEncryptionKey))
	}
}

func (Game) Launch(host *engine.Host) {
	startStage := engine.LaunchParams.StartStage
	if startStage == "" {
		var err error
		startStage, err = host.AssetDatabase().ReadText(stages.EntryPointAssetKey)
		if err != nil {
			slog.Error("failed to read the entry point stage id from the asset database", "key", stages.EntryPointAssetKey, "error", err)
			host.Close()
			return
		}
	}
	stageData, err := host.AssetDatabase().Read(startStage)
	if err != nil {
		slog.Error("failed to read the entry point stage", "stage", startStage, "error", err)
		host.Close()
		return
	}
	s, err := stages.Deserialize(stageData)
	if err != nil {
		slog.Error("failed to deserialize the entry point stage", "stage", startStage, "error", err)
		host.Close()
		return
	}
	gh := game_host.NewGameHost(host)
	host.SetGame(gh)
	loadResult := s.Load(host)
	gh.MainLoaded(host, loadResult)
}

func getGame() bootstrap.GameInterface { return Game{} }
`

const srcLaunchJsonFileData = `{
	"version": "0.2.0",
	"configurations": [
		{
			"name": "Debug Game",
			"type": "go",
			"request": "launch",
			"mode": "auto",
			"program": "${workspaceFolder}/src",
			"cwd": "${workspaceFolder}",
			"buildFlags": "-tags=debug",
			"env": {
				"CGO_ENABLED": "0",
			}
		}, {
			"name": "Trace Game",
			"type": "go",
			"request": "launch",
			"mode": "auto",
			"program": "${workspaceFolder}/src",
			"cwd": "${workspaceFolder}",
			"args": ["-trace"],
			"buildFlags": "-tags=debug",
			"env": {
				"CGO_ENABLED": "0",
			}
		}, {
			"name": "Launch Game",
			"type": "go",
			"request": "launch",
			"mode": "auto",
			"program": "${workspaceFolder}/src",
			"cwd": "${workspaceFolder}",
			"env": {
				"CGO_ENABLED": "0",
			}
		}
	]
}
`

func (pfs *FileSystem) createCodeProject(engineRoot string) error {
	defer tracing.NewRegion("FileSystem.createCodeProject").End()
	slog.Info("creating project code structure")
	if err := pfs.Mkdir(ProjectCodeFolder, os.ModePerm); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := pfs.Mkdir(ProjectCodeGameHostFolder, os.ModePerm); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := pfs.Mkdir(ProjectBuildFolder, os.ModePerm); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	} else if err := pfs.WriteFile(filepath.Join(ProjectBuildFolder, ".gitignore"), []byte("*\n"), os.ModePerm); err != nil {
		return err
	}
	if err := pfs.Mkdir(ProjectVSCodeFolder, os.ModePerm); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	slog.Info("creating workspace management files")
	goVersion := strings.Split(strings.TrimPrefix(runtime.Version(), "go"), " ")[0]
	gitignoreFile := []byte(srcGitignoreFileData)
	if err := pfs.WriteFile(ProjectGitignoreFile, gitignoreFile, os.ModePerm); err != nil {
		return err
	}
	modFile := []byte(fmt.Sprintf(srcModFileData, goVersion))
	if err := pfs.WriteFile(ProjectModFile, modFile, os.ModePerm); err != nil {
		return err
	}
	if err := pfs.WriteFile(ProjectLaunchJsonFile, []byte(srcLaunchJsonFileData), os.ModePerm); err != nil {
		return err
	}
	slog.Info("creating game bootstrap code files")
	if !pfs.Exists(ProjectCodeGameHost) {
		if !pfs.Exists(InputActionsPath) {
			if err := pfs.WriteFile(InputActionsPath, []byte("[]\n"), 0644); err != nil {
				return err
			}
		}
		if err := pfs.WriteFile(ProjectCodeGameHost, []byte(srcGameHostFileData), os.ModePerm); err != nil {
			return err
		}
	} else {
		slog.Info("the project game host file is already created, skipping it's creation")
	}
	if err := pfs.WriteFile(ProjectCodeGame, []byte(srcGameFileData), os.ModePerm); err != nil {
		return err
	}
	runtimeSource, err := os.OpenRoot(engineRoot)
	if err != nil {
		return err
	}
	defer runtimeSource.Close()
	mains := []string{"main.go", "main.std.go", "main.android.go", "main.darwin.go", "main_js.go"}
	for i := range mains {
		main, err := runtimeSource.ReadFile(mains[i])
		if mains[i] == "main_js.go" && errors.Is(err, os.ErrNotExist) {
			// Older pinned SDKs use main.std.go on every platform.
			continue
		}
		if err != nil {
			return err
		}
		if err := pfs.WriteFile(filepath.Join(ProjectCodeFolder, mains[i]), main, os.ModePerm); err != nil {
			return err
		}
	}
	return nil
}

func (pfs *FileSystem) ReadModName() string {
	defer tracing.NewRegion("FileSystem.ReadModName").End()
	name := "game"
	str, err := pfs.ReadFile("src/go.mod")
	if err != nil {
		return name
	}
	if path := modfile.ModulePath(str); path != "" {
		name = path
	}
	return name
}

// Emit the generated lifecycle and any missing POD registrations. Existing
// explicit registrations still require the registering package's init.
func (pfs *FileSystem) WriteDataBindingRegistryInit(bindings []codegen.GeneratedType) error {
	src, err := bindingRegistrySource(bindings)
	if err != nil {
		return err
	}
	if old, err := pfs.ReadFile(EntityDataBindingInit); err == nil && bytes.Equal(old, src) {
		return nil
	}
	return pfs.WriteFile(EntityDataBindingInit, src, 0644)
}

func bindingRegistrySource(bindings []codegen.GeneratedType) ([]byte, error) {
	imports := make(map[string]string)
	var generated []codegen.GeneratedType
	for _, g := range bindings {
		path := g.PkgPath
		if g.MainPackage {
			path = "main"
		}
		if g.AutoRegister || g.Lifecycle.Persistent {
			generated = append(generated, g)
			imports["kaijuengine.com/engine"] = "kaijuEngine"
			if g.Metadata != "" {
				imports["kaijuengine.com/engine/component_schema/go_binding"] = "kaijuSchema"
			}
			if g.Lua != nil {
				addLuaImports(imports, g.Type)
			}
			if g.Lifecycle.HasTicks() {
				imports["kaijuengine.com/matrix"] = "kaijuMatrix"
			}
			addAnimationImports(imports, g)
			if path != "main" {
				imports[path] = ""
			}
		}
		if g.RegistrationPkgPath != "" {
			path = g.RegistrationPkgPath
		}
		if _, ok := imports[path]; !ok && path != "main" {
			imports[path] = "_"
		}
	}
	var f strings.Builder
	f.WriteString(`// Code generated by Kaiju Engine Editor; DO NOT EDIT.

package main

`)
	if len(imports) > 0 {
		f.WriteString("import (\n")
		for i, path := range slices.Sorted(maps.Keys(imports)) {
			if imports[path] == "" {
				imports[path] = fmt.Sprintf("binding%d", i)
			}
			fmt.Fprintf(&f, "%s %q\n", imports[path], path)
		}
		f.WriteString(")\n")
	}
	if len(generated) > 0 {
		slices.SortFunc(generated, func(a, b codegen.GeneratedType) int {
			return strings.Compare(a.RegisterKey, b.RegisterKey)
		})
		for _, g := range generated {
			if g.Lua != nil {
				writeLuaWrapper(&f, g)
			}
		}
		f.WriteString("\nfunc init() {\n")
		for _, g := range generated {
			if g.Metadata != "" {
				fmt.Fprintf(&f, "kaijuSchema.RegisterMetadata(%q,%q)\n", g.RegisterKey, g.Metadata)
			}
			name := g.Name
			if !g.MainPackage {
				name = imports[g.PkgPath] + "." + name
			}
			if g.Lifecycle.Persistent {
				writeComponentHooks(&f, name, g)
				if err := writeAnimationBindings(&f, imports, name, g); err != nil {
					return nil, err
				}
				continue
			}
			if g.PointerReceiver {
				name = "&" + name
			}
			fmt.Fprintf(&f, "kaijuEngine.RegisterEntityData(%s{})\n", name)
		}
		f.WriteString("}\n")
	}
	return format.Source([]byte(f.String()))
}

// Follow actual field types. A quoted record key in generated source
// can itself contain a package alias.
func addLuaImports(imports map[string]string, t reflect.Type) {
	switch t.PkgPath() {
	case "kaijuengine.com/engine_entity_data/content_id":
		imports[t.PkgPath()] = "kaijuContent"
	case "kaijuengine.com/matrix":
		imports[t.PkgPath()] = "kaijuMatrix"
	default:
		switch t.Kind() {
		case reflect.Float32, reflect.Float64:
			imports["kaijuengine.com/matrix"] = "kaijuMatrix"
		case reflect.Struct:
			for f := range t.Fields() {
				addLuaImports(imports, f.Type)
			}
		case reflect.Array, reflect.Slice:
			addLuaImports(imports, t.Elem())
		}
	}
}

// Give each Lua component a typed POD layout and the same scheduling path as
// a native component. The private runtime state never enters the archive.
func writeLuaWrapper(f *strings.Builder, g codegen.GeneratedType) {
	fmt.Fprintf(f, "type %s struct {\n", g.Name)
	for i, field := range g.Fields {
		fmt.Fprintf(f, "%s %s %q\n", field.Name, g.Lua.Types[i], string(field.Tag))
	}
	f.WriteString("script kaijuEngine.LuaBehaviour\n}\n")
	fmt.Fprintf(f, "func (c *%s) Start(ctx kaijuEngine.Context) {\nc.script.Start(ctx,%q,%q,map[string]any{\n", g.Name, g.Lua.Text, g.Lua.Path)
	for _, field := range g.Fields {
		fmt.Fprintf(f, "%q:c.%s,\n", field.Tag.Get("field"), field.Name)
	}
	f.WriteString("})\n}\n")
	fmt.Fprintf(f, "func (c *%s) Destroy(ctx kaijuEngine.Context) { c.script.Destroy(ctx) }\n", g.Name)
	for _, phase := range []struct {
		name    string
		enabled bool
	}{
		{"Update", g.Lifecycle.Update}, {"FixedUpdate", g.Lifecycle.FixedUpdate}, {"LateUpdate", g.Lifecycle.LateUpdate},
	} {
		if phase.enabled {
			fmt.Fprintf(f, "func (c *%s) %s(ctx kaijuEngine.Context,dt kaijuMatrix.Float) { c.script.%s(ctx,dt) }\n", g.Name, phase.name, phase.name)
		}
	}
}

// Each participating type gets one direct loop per implemented phase. The
// engine supplies only active batches, so no type checks or per-slot lifecycle
// decisions are necessary on a tick.
func writeComponentHooks(f *strings.Builder, name string, g codegen.GeneratedType) {
	fmt.Fprintf(f, "kaijuEngine.RegisterComponent[%s](kaijuEngine.ComponentHooks[%s]{\n", name, name)
	if g.RegisterKey != g.Pkg+"."+g.Name {
		fmt.Fprintf(f, "ID: %q,\n", g.RegisterKey)
	}
	if !g.AutoRegister {
		f.WriteString("AlreadyRegistered: true,\n")
	}
	l := g.Lifecycle
	if l.Start {
		fmt.Fprintf(f, "Start: (*%s).Start,\n", name)
	}
	if l.Destroy {
		fmt.Fprintf(f, "Destroy: (*%s).Destroy,\n", name)
	}
	for _, phase := range []struct {
		name    string
		enabled bool
	}{{"Update", l.Update}, {"FixedUpdate", l.FixedUpdate}, {"LateUpdate", l.LateUpdate}} {
		if !phase.enabled {
			continue
		}
		fmt.Fprintf(f, `%s: func(batches []*kaijuEngine.ComponentBatch[%s], dt kaijuMatrix.Float) {
			for _, b := range batches {
				for _, i := range b.Active {
					b.Values[i].%s(kaijuEngine.Context{Host: b.Host, Entity: b.Entities[i]}, dt)
				}
			}
		},
`, phase.name, name, phase.name)
	}
	f.WriteString("})\n")
}
