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
	"runtime"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/platform/profiler/tracing"
)

var skipFiles = []string{
	"main.ed.go",
	"main.ed.dbg.go",
	"main.test.go",
	"build/generator.go",
}

const srcWorkFileData = `go %s

use (
	./src
	./kaiju
)
`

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

# Kaiju engine code
#   Feel free to comment this out if you modify the engine code in your project
kaiju/
`

const srcModFileData = `module game

go %s
`

const srcGameHostFileData = `package game_host

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
)

type GameHost struct {
	// Developer should fill in structure and NewGameHost as needed
}

func NewGameHost(host *engine.Host) *GameHost {
	return &GameHost{}
}

func (g *GameHost) MainLoaded(host *engine.Host, mainStage stages.LoadResult) {
	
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
			if _, err := os.Stat(filepath.Join(pDir, "../kaiju")); err == nil {
				if _, err := os.Stat(filepath.Join(pDir, "../src/go.mod")); err == nil {
					if _, err := os.Stat(filepath.Join(pDir, "../build/game.dat")); err == nil {
						dat = filepath.Join(pDir, "../build/game.dat")
					}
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

func (pfs *FileSystem) createCodeProject() error {
	defer tracing.NewRegion("FileSystem.ReadcreateCodeProjectModName").End()
	slog.Info("creating project code structure")
	if err := pfs.Mkdir(KaijuSrcFolder, os.ModePerm); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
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
	workFile := []byte(fmt.Sprintf(srcWorkFileData, goVersion))
	if err := pfs.WriteFile(ProjectWorkFile, workFile, os.ModePerm); err != nil {
		return err
	}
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
		if err := pfs.WriteFile(ProjectCodeGameHost, []byte(srcGameHostFileData), os.ModePerm); err != nil {
			return err
		}
	} else {
		slog.Info("the project game host file is already created, skipping it's creation")
	}
	if err := pfs.WriteFile(ProjectCodeGame, []byte(srcGameFileData), os.ModePerm); err != nil {
		return err
	}
	mains := []string{"main.go", "main.std.go", "main.android.go", "main.darwin.go"}
	for i := range mains {
		main, err := EngineFS.ReadFile(mains[i])
		if err != nil {
			return err
		}
		if err := pfs.WriteFile(filepath.Join(ProjectCodeFolder, mains[i]), main, os.ModePerm); err != nil {
			return err
		}
	}
	slog.Info("copying over all of the Kiaju engine source code")
	return EngineFS.CopyFolder(pfs, ".", "kaiju", []string{".exe"})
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

// Explicit registrations only need their package initialized. Use stable
// aliases for generated calls, even if packages share a declared name.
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
	var automatic []codegen.GeneratedType
	for _, g := range bindings {
		path := g.PkgPath
		if g.MainPackage {
			path = "main"
		}
		if g.AutoRegister {
			automatic = append(automatic, g)
			imports["kaijuengine.com/engine"] = "kaijuEngine"
			if path != "main" {
				imports[path] = ""
			}
			continue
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
	if len(automatic) > 0 {
		slices.SortFunc(automatic, func(a, b codegen.GeneratedType) int {
			return strings.Compare(a.RegisterKey, b.RegisterKey)
		})
		f.WriteString("\nfunc init() {\n")
		for _, g := range automatic {
			name := g.Name
			if !g.MainPackage {
				name = imports[g.PkgPath] + "." + name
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
