/******************************************************************************/
/* project.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/internal/gobuild"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/engine_entity_data/engine_entity_data_particles"
	"kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/engine_entity_data/engine_entity_data_terrain"
	"kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type GameBuildMode int

const (
	GameBuildModeDebug GameBuildMode = iota
	GameBuildModeRelease
)

// Project is the mediator/container for all information about the developer's
// project. This type is used to access the file system, project specific
// settings, content, cache, and anything related to the project.
type Project struct {
	guidMu sync.Mutex
	// OnNameChange will fire whenever [SetName] is called, it will pass the
	// name that was set as the argument.
	OnNameChange        func(string)
	OnEntityDataUpdated events.EventWithArg[[]codegen.GeneratedType]
	fileSystem          project_file_system.FileSystem
	cacheDatabase       content_database.Cache
	Settings            Settings
	entityData          []codegen.GeneratedType
	entityDataMap       map[string]*codegen.GeneratedType
	contentSerializers  map[string]func(content_archive.FileReader, []byte) ([]byte, error)
	readingCode         bool
	isCompiling         atomic.Bool
}

// EntityData returns all of the generated/reflected entity data binding types
func (p *Project) EntityData() []codegen.GeneratedType { return p.entityData }

// EntityDataBinding will search through the generated/reflected entity data
// binding types for the one with the matching registration key
func (p *Project) EntityDataBinding(name string) (codegen.GeneratedType, bool) {
	if g, ok := p.entityDataMap[name]; !ok {
		return codegen.GeneratedType{}, ok
	} else {
		return *g, ok
	}
}

// IsValid will return if this project has been constructed by simply returning
// if the file system for it has is valid.
func (p *Project) IsValid() bool { return p.fileSystem.IsValid() }

// FileSystem returns a pointer to [project_file_system.FileSystem]
func (p *Project) FileSystem() *project_file_system.FileSystem {
	return &p.fileSystem
}

// ContentDatabase returns a pointer to [cache_database.CacheDatabase]
func (p *Project) CacheDatabase() *content_database.Cache {
	return &p.cacheDatabase
}

// Initialize constructs a new project that is bound to the given path. This
// function can fail if the project path already exists and is not empty, or if
// the supplied path is to that of a file and not a folder.
func (p *Project) Initialize(path, templatePath string, editorVersion float64) error {
	defer tracing.NewRegion("Project.Initialize").End()
	var err error
	if err = ensurePathIsNewOrEmpty(path); err != nil {
		return err
	}
	if p.fileSystem, err = project_file_system.New(path); err != nil {
		return err
	}
	if templatePath != "" {
		if s, err := os.Stat(templatePath); err != nil && s.IsDir() {
			return fmt.Errorf("the path '%s' is not a valid template", templatePath)
		}
		if err = filesystem.Unzip(templatePath, path); err != nil {
			return err
		}
		p.TryUpgrade()
	} else if err = p.fileSystem.SetupStructure(); err != nil {
		return err
	}
	if err = p.cacheDatabase.Build(&p.fileSystem); err != nil {
		slog.Error("failed to read the cache database", "error", err)
		return err
	}
	p.Settings = Settings{}
	if err = p.Settings.load(&p.fileSystem); err != nil {
		return ConfigLoadError{Err: err}
	}
	p.Settings.EditorVersion = editorVersion
	p.commonInit()
	return nil
}

// Close will finalize the closing of the project and save any unsaved
// configurations for the project. An error can be returned if there was an
// error saving the config.
func (p *Project) Close() error {
	defer tracing.NewRegion("Project.Close").End()
	return p.Settings.Save(&p.fileSystem)
}

// Open constructs an existing project given a target folder. This function can
// fail if the target path is not a folder, or if the folder is deemed to not be
// a project. This will open a project in an empty folder. A project that is
// opened will check that all the base folder structure is in place and if not,
// it will create the missing folders.
func (p *Project) Open(path string) error {
	defer tracing.NewRegion("Project.Open").End()
	p.reconstruct()
	if s, err := os.Stat(path); err != nil {
		return ProjectOpenError{Path: path, IsMissing: true}
	} else if !s.IsDir() {
		return ProjectOpenError{Path: path, IsFile: true}
	}
	var err error
	if p.fileSystem, err = project_file_system.New(path); err != nil {
		return err
	}
	if err = p.fileSystem.EnsureDatabaseExists(); err != nil {
		return ProjectOpenError{Path: path}
	}
	if err = p.cacheDatabase.Build(&p.fileSystem); err != nil {
		slog.Error("failed to read the cache database", "error", err)
		return err
	}
	p.Settings = Settings{}
	if err = p.Settings.load(&p.fileSystem); err != nil {
		return ConfigLoadError{Err: err}
	}
	p.commonInit()
	return nil
}

func (p *Project) commonInit() {
	p.initializeCustomSerializers()
	if err := p.PackageDebug(); err != nil {
		slog.Warn("writing initial debug index", "error", err)
	}
}

// Name will return the name that has been set for this project. If the name is
// not set, either the project hasn't been setup/selected or it is an error.
func (p *Project) Name() string { return p.Settings.Name }

// SetName will update the name of the project and save the project config file.
// When the name is successfully set, the [OnNameChange] func will be called.
func (p *Project) SetName(name string) {
	defer tracing.NewRegion("Project.SetName").End()
	name = strings.TrimSpace(name)
	if name == "" || p.Settings.Name == name { // TODO: panic
		return
	}
	p.Settings.Name = name
	p.Settings.Save(&p.fileSystem)
	if p.OnNameChange != nil {
		p.OnNameChange(p.Settings.Name)
	}
	p.Settings.Android.RootProjectName = p.Settings.Name
	p.writeProjectTitle()
}

// CompileDebug will build all of the Go code for the project without
// launching it. The build will be compiled using the 'debug' tag.
func (p *Project) CompileDebug() {
	defer tracing.NewRegion("Project.CompileDebug").End()
	p.CompileWithTags("debug")
}

// CompileRelease will build all of the Go code for the project without
// launching it.
func (p *Project) CompileRelease() {
	defer tracing.NewRegion("Project.CompileRelease").End()
	p.CompileWithTags()
}

// CompileGame will build all of the Go code for the project without launching
// it. Internally, this will call [Project.CompileDebug] or [Project.CompileRelease] based on the
// supplied buildMode.
func (p *Project) CompileGame(buildMode GameBuildMode) {
	switch buildMode {
	case GameBuildModeDebug:
		p.CompileDebug()
	case GameBuildModeRelease:
		p.CompileRelease()
	}
}

// CompileWithTags will build all of the Go code for the project without
// launching it. Any errors during the build process will be contained within an
// error slog. Look for the fields "error", "log", and "errorlog" for more
// details.
func (p *Project) CompileWithTags(tags ...string) {
	if err := p.CompileChecked(tags...); err != nil {
		slog.Error("project build failed", "error", err)
	}
}

// CompileChecked returns compilation errors to non-interactive callers.
func (p *Project) CompileChecked(tags ...string) error {
	defer tracing.NewRegion("Project.CompileWithTags").End()

	for !p.isCompiling.CompareAndSwap(false, true) {
		time.Sleep(time.Millisecond)
	}
	defer p.isCompiling.Store(false)

	if !p.fileSystem.Exists(project_file_system.ProjectCodeGameTitle) {
		p.writeProjectTitle()
	}
	if err := p.fileSystem.WriteDataBindingRegistryInit(p.entityData); err == nil {
		slog.Info("successfully created data binding init registry")
	} else {
		return fmt.Errorf("write data binding registry: %w", err)
	}
	args := []string{
		"build",
		"-o", project_file_system.ProjectBuildFolder + "/",
	}
	if len(tags) > 0 {
		tagList := strings.Join(tags, ",")
		slog.Info("compiling the project with tags", "tags", tagList)
		args = append(args, fmt.Sprintf("-tags=%s", tagList))
	} else {
		slog.Info("compiling the project")
	}
	if !slices.Contains(tags, "debug") {
		args = append(args, `-ldflags=-s -w`)
	}
	args = append(args, "./src")
	cmd := gobuild.Command(args...)
	cmd.Dir = p.fileSystem.Name()
	var stderr, stdout bytes.Buffer
	cmd.Stderr, cmd.Stdout = &stderr, &stdout
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("compile: %w\n%s%s", err, stdout.String(), stderr.String())
	}
	slog.Info("project executable successfully compiled")
	return nil
}

func (p *Project) packagePath() string {
	return filepath.Join(p.fileSystem.FullPath(project_file_system.ProjectBuildFolder), "game.dat")
}

func (p *Project) PackageDebug() error {
	return p.cacheDatabase.WriteDebugIndex(&p.fileSystem, stages.EntryPointAssetKey, p.Settings.EntryPointStage)
}

func (p *Project) Package(reader content_archive.FileReader) error {
	defer tracing.NewRegion("Project.Package").End()
	outPath := p.packagePath()
	allReferencedContent, err := p.packageContent()
	if err != nil {
		return err
	}
	files := make([]content_archive.SourceContent, 0, len(allReferencedContent))
	aliases := map[string]string{}
	for i := range allReferencedContent {
		relPath := allReferencedContent[i].ContentPath()
		sc := content_archive.SourceContent{
			Key:      allReferencedContent[i].Id(),
			FullPath: filepath.Join(p.fileSystem.FullPath(relPath)),
		}
		if s, ok := p.contentSerializers[allReferencedContent[i].Config.Type]; ok {
			sc.CustomSerializer = s
		}
		files = append(files, sc)
		// Preserve the original product for source queries and legacy draws.
		// Ship independently addressable groups for the streaming draw path.
		if allReferencedContent[i].Config.Type == (content_database.Mesh{}).TypeName() {
			raw, err := p.fileSystem.ReadFile(relPath)
			if err != nil {
				return err
			}
			if !kaiju_mesh.IsGLB(raw) || !bytes.Contains(raw, []byte(vg.BlobFormat)) {
				continue
			}
			set, err := kaiju_mesh.DeserializeSet(raw)
			if err != nil {
				return fmt.Errorf("packing mesh %s: %w", sc.Key, err)
			}
			for section, mesh := range set.Meshes {
				if mesh.VirtualizedGeometry == nil {
					continue
				}
				ref := kaiju_mesh.MeshRefString(sc.Key, mesh.Key)
				if section == 0 && ref != sc.Key {
					aliases[vg.ArchiveMeshKey(sc.Key)] = vg.ArchiveMeshKey(ref)
				}
				mesh.VirtualizedGeometry.ArchiveEntries(ref, uint32(section), mesh.Verts, func(key string, data []byte) {
					files = append(files, content_archive.SourceContent{Key: key, RawData: data})
				})
			}
		}
	}
	for _, cc := range allReferencedContent {
		if cc.Filter() != "" {
			aliases["#filter/"+cc.Id()] = cc.Filter()
		}
		if !cc.Virtual {
			aliases[cc.Path] = cc.Id()
			aliases[strings.TrimPrefix(cc.Path, "Content/")] = cc.Id()
		}
	}
	aliasData, err := json.Marshal(aliases)
	if err != nil {
		return err
	}
	files = append(files, content_archive.SourceContent{Key: ".content-paths", RawData: aliasData})
	geometrySettings, err := json.Marshal(p.Settings.VirtualizedGeometry.Normalized())
	if err != nil {
		return err
	}
	files = append(files, content_archive.SourceContent{Key: vg.SettingsKey, RawData: geometrySettings})
	stock, err := p.fileSystem.ReadDir(project_file_system.StockFolder)
	if err != nil {
		return err
	}
	for i := range stock {
		if stock[i].IsDir() {
			slog.Warn("the stock directory shouldn't have any subfolders")
			continue
		}
		name := stock[i].Name()
		files = append(files, content_archive.SourceContent{
			Key:      name,
			FullPath: p.fileSystem.FullPath(filepath.Join(project_file_system.StockFolder, name)),
		})
	}
	files = append(files, content_archive.SourceContent{
		Key:     stages.EntryPointAssetKey,
		RawData: []byte(p.Settings.EntryPointStage),
	})
	err = content_archive.CreateArchiveFromFiles(reader, outPath,
		files, []byte(p.Settings.ArchiveEncryptionKey))
	if err != nil {
		slog.Error("failed to package game content", "error", err)
	} else {
		slog.Info("successfully packaged game content", "path", outPath)
	}
	return err
}

func (p *Project) Run(args ...string) {
	defer tracing.NewRegion("Project.Run").End()
	if len(args) > 0 {
		slog.Info("compiling the project with args", "args", strings.Join(args, ","))
	} else {
		slog.Info("compiling the project")
	}
	files, err := p.fileSystem.ReadDir(project_file_system.ProjectBuildFolder)
	if err != nil {
		slog.Error("failed to run, could not locate the files in the project's build folder", "error", err)
		return
	}
	target := ""
	for i := range files {
		if filepath.Ext(files[i].Name()) == ".dat" {
			continue
		}
		target = files[i].Name()
	}
	if target == "" {
		slog.Error("failed to run, could not find the executable file")
		return
	}
	target = filepath.Join(project_file_system.ProjectBuildFolder, target)
	targetPath := p.fileSystem.FullPath(target)
	cmd := exec.Command(targetPath, args...)
	cmd.Dir = p.fileSystem.Name()
	outPipe, err := cmd.StderrPipe()
	if err != nil {
		slog.Warn("failed to grab the stdout pipe, no logs will be read")
		return
	}

	scanner := bufio.NewScanner(outPipe)
	if err := cmd.Start(); err != nil {
		slog.Error("failed to run", "error", err)
		return
	}

	asStr := func(k string, m map[string]any) (string, bool) {
		if iface, ok := m[k]; ok {
			if v, ok := iface.(string); ok {
				return v, true
			}
		}
		return "", false
	}
	for scanner.Scan() {
		logText := scanner.Text()
		log := map[string]any{}
		if err := json.Unmarshal([]byte(logText), &log); err == nil {
			if lvl, ok := asStr("level", log); ok {
				if msg, ok := asStr("message", log); ok {
					delete(log, "level")
					delete(log, "message")
					vals := make([]any, 0, len(log)*2)
					for k, v := range log {
						vals = append(vals, k, v)
					}
					switch lvl {
					case "INFO":
						slog.Info(msg, vals...)
					case "WARN":
						slog.Warn(msg, vals...)
					case "ERROR":
						slog.Error(msg, vals...)
					}
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		slog.Warn("failed while reading process logs", "error", err)
	}
	if err := cmd.Wait(); err != nil {
		slog.Error("process exited with error", "error", err)
	}
}

func (p *Project) ReadSourceCode() {
	defer tracing.NewRegion("Project.ReadSourceCode").End()
	if p.readingCode {
		return
	}
	p.readingCode = true
	defer func() {
		p.ensureBuiltInEntityDataBindings()
		p.entityDataMap = make(map[string]*codegen.GeneratedType)
		for i := range p.entityData {
			p.entityDataMap[p.entityData[i].RegisterKey] = &p.entityData[i]
		}
		slog.Info("completed reading through code for bindable data", "count", len(p.entityData))
		p.OnEntityDataUpdated.Execute(p.entityData)
		p.readingCode = false
	}()

	p.entityData = p.entityData[:0]
	p.entityDataMap = make(map[string]*codegen.GeneratedType)
	slog.Info("reading through project code to find bindable data")
	kaijuRoot, err := os.OpenRoot(filepath.Join(p.fileSystem.Name(), "kaiju"))
	if err != nil {
		slog.Error("failed to read the kaiju source code folder for the project", "error", err)
		return
	}
	defer kaijuRoot.Close()

	kaijuBindings, err := os.OpenRoot(filepath.Join(p.fileSystem.Name(), "kaiju/engine_entity_data"))
	if err != nil {
		slog.Error("failed to read the kaiju engine entity data folder for the project", "error", err)
		return
	}
	defer kaijuBindings.Close()

	srcRoot, err := os.OpenRoot(filepath.Join(p.fileSystem.Name(), "src"))
	if err != nil {
		slog.Error("failed to read the source code folder for the project", "error", err)
		return
	}
	defer srcRoot.Close()

	a, _ := codegen.Walk(kaijuRoot, kaijuBindings, "kaijuengine.com")
	b, _ := codegen.Walk(srcRoot, srcRoot, p.fileSystem.ReadModName())
	p.entityData = append(a, b...)
}

func (p *Project) ensureBuiltInEntityDataBindings() {
	builtIns := []codegen.GeneratedType{
		codegen.GeneratedTypeFromValue(engine_entity_data_camera.BindingKey(), engine_entity_data_camera.CameraEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_light.BindingKey(), engine_entity_data_light.LightEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_particles.BindingKey(), engine_entity_data_particles.ParticleSystemEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_physics.BindingKey(), engine_entity_data_physics.Box3DBodyEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_terrain.BindingKey(), engine_entity_data_terrain.TerrainEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_tween_transform.TimelineBindingKey(), engine_entity_data_tween_transform.TimelineEntityData{}),
	}
	for _, joint := range engine_entity_data_physics.JointBindings() {
		builtIns = append(builtIns, codegen.GeneratedTypeFromValue(pod.QualifiedNameForLayout(joint), joint))
	}
	for i := range builtIns {
		found := false
		for j := range p.entityData {
			if p.entityData[j].RegisterKey == builtIns[i].RegisterKey {
				found = true
				break
			}
		}
		if !found {
			p.entityData = append(p.entityData, builtIns[i])
		}
	}
}

func (p *Project) TryUpgrade() error {

	if err := p.fileSystem.TryUpgrade(); err != nil {
		return err
	}
	p.writeProjectTitle()
	return nil
}

func (p *Project) ExportAsTemplate(path, name string) error {
	if !strings.HasSuffix(name, ".zip") {
		name += ".zip"
	}
	fullPath := filepath.Join(path, name)
	slog.Info("Creating template project...", "path", fullPath)
	if _, err := os.Stat(fullPath); err == nil {
		return fmt.Errorf("export template path '%s' already exists: %v", fullPath, err)
	}
	err := filesystem.Zip(p.fileSystem.FullPath(""), fullPath,
		[]string{"database/project.json"},
		[]string{"build", "kaiju", ".kaiju"},
		[]string{".exe"})
	if err != nil {
		slog.Info("Failed to create template project", "path", fullPath, "error", err)
		return err
	}
	slog.Info("Project template created successfully", "path", fullPath)
	return nil
}

func (p *Project) reconstruct() {
	defer tracing.NewRegion("Project.reconstruct").End()
	*p = Project{}
}

func ensurePathIsNewOrEmpty(path string) error {
	defer tracing.NewRegion("Project.ensurePathIsNewOrEmpty").End()
	if stat, err := os.Stat(path); err == nil {
		if !stat.IsDir() {
			return fmt.Errorf("the supplied path '%s' is a file", path)
		}
		if stat.IsDir() {
			dir, err := os.ReadDir(path)
			if err != nil {
				return fmt.Errorf("failed to check the path '%s' for existing files: %v", path, err)
			}
			if len(dir) > 0 {
				return fmt.Errorf("the specified path '%s' is not empty", path)
			}
		}
	}
	return nil
}
