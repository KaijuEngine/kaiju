/******************************************************************************/
/* project.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/internal/gobuild"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	navdata "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
	"kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
	vt "kaijuengine.com/rendering/virtual_texture"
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
	Preview PreviewSelection
	guidMu  sync.Mutex
	// OnNameChange will fire whenever [SetName] is called, it will pass the
	// name that was set as the argument.
	OnNameChange        func(string)
	OnEntityDataUpdated events.EventWithArg[[]codegen.GeneratedType]
	fileSystem          project_file_system.FileSystem
	cacheDatabase       content_database.Cache
	Settings            Settings
	entityData          []codegen.GeneratedType
	entityDataMap       stageBindings
	readCodeMu          sync.Mutex
	entityDataMu        sync.RWMutex
	buildMu             sync.Mutex
}

// EntityData returns a read-only snapshot of the discovered bindings.
func (p *Project) EntityData() []codegen.GeneratedType {
	p.entityDataMu.RLock()
	defer p.entityDataMu.RUnlock()
	return p.entityData
}

// EntityDataBinding will search through the generated/reflected entity data
// binding types for the one with the matching registration key
func (p *Project) EntityDataBinding(name string) (codegen.GeneratedType, bool) {
	p.entityDataMu.RLock()
	defer p.entityDataMu.RUnlock()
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

// Initialize creates a project in a new or empty folder. An existing .git
// directory is allowed and preserved.
func (p *Project) Initialize(path, templatePath string, editorVersion float64) error {
	return p.InitializeWithEngine(path, templatePath, editorVersion, EngineConfig{Mode: "managed"})
}

func (p *Project) InitializeWithEngine(path, templatePath string, editorVersion float64, config EngineConfig) error {
	defer tracing.NewRegion("Project.Initialize").End()
	if config.Mode == "" {
		config.Mode = "managed"
	}
	var err error
	if err = ensurePathIsNewOrEmpty(path); err != nil {
		return err
	}
	var template *zip.ReadCloser
	if templatePath != "" {
		template, err = zip.OpenReader(templatePath)
		if err != nil {
			return fmt.Errorf("open project template %q: %w", templatePath, err)
		}
		defer template.Close()
		// ZIPs can imply a directory through its children without listing it.
		if info, err := fs.Stat(template, project_file_system.ContentFolder); err != nil || !info.IsDir() {
			return fmt.Errorf("project template %q is missing the %s/ directory at the ZIP root. Create the ZIP from inside the project folder", templatePath, project_file_system.ContentFolder)
		}
	}
	if p.fileSystem, err = project_file_system.New(path); err != nil {
		return err
	}
	// Validate the requested SDK before writing any game files so a failed
	// checkout or pin can be corrected and retried in the same directory.
	config, engineRoot, err := p.fileSystem.ResolveEngine(config, true)
	if err != nil {
		return err
	}
	if err := p.fileSystem.CheckUIRefresh(config, engineRoot); err != nil {
		return err
	}
	if template != nil {
		if err = filesystem.UnzipReaderExcept(&template.Reader, path, ".git"); err != nil {
			return err
		}
		if err = p.fileSystem.MkdirAll(project_file_system.StockFolder, 0755); err != nil {
			return err
		}
		if !p.fileSystem.Exists(project_file_system.ProjectConfigFile) {
			if err = p.fileSystem.WriteFile(project_file_system.ProjectConfigFile, []byte("{}"), 0600); err != nil {
				return err
			}
		}
		if err = p.fileSystem.RefreshStockForEngine(config, engineRoot); err != nil {
			return err
		}
	} else if err = p.fileSystem.SetupStructure(engineRoot); err != nil {
		return err
	}
	if err = p.createAgentGuide(); err != nil {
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
	if err = p.useEngine(config, engineRoot); err != nil {
		return err
	}
	if err = p.Settings.Save(&p.fileSystem); err != nil {
		return err
	}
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
	crashreport.Breadcrumb("Opening project")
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
	if p.fileSystem.Exists(project_file_system.EngineConfigFile) {
		cfg, err := p.EngineConfig()
		if err != nil {
			return err
		}
		if cfg.Mode != "embedded" || p.fileSystem.Exists(project_file_system.KaijuSrcFolder) {
			if err := p.configureEngine(cfg, false); err != nil {
				return err
			}
		}
	} else if p.fileSystem.Exists(project_file_system.KaijuSrcFolder) {
		// Legacy embedded projects have no pin or generated workspace.
		files, err := p.lightingStockUpgrade(p.fileSystem.FullPath(project_file_system.KaijuSrcFolder))
		if err != nil {
			return err
		}
		if err := publishEngineFiles(&p.fileSystem, files); err != nil {
			return err
		}
	}
	p.commonInit()
	return nil
}

func (p *Project) commonInit() {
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
	if err := p.writeProjectTitle(); err != nil {
		slog.Error("could not set the title in source", "error", err)
	}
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

// CompileChecked compiles without packaging or starting the game.
func (p *Project) CompileChecked(tags ...string) error {
	p.buildMu.Lock()
	defer p.buildMu.Unlock()
	if _, err := p.prepareBindings(tags, gobuild.Environment()); err != nil {
		return err
	}
	_, err := p.buildOutputs(nil, nil, "", nil, tags...)
	return err
}

// BuildDesktop compiles and packages one build. If provided, start receives
// the exact executable produced by this build while the output is still
// protected from concurrent builds. It should return once the process starts.
func (p *Project) BuildDesktop(reader content_archive.FileReader, start func(string) error, tags ...string) error {
	_, err := p.BuildDesktopResult(reader, start, tags...)
	return err
}

func (p *Project) BuildDesktopResult(reader content_archive.FileReader, start func(string) error, tags ...string) (BuildResult, error) {
	return p.BuildStageResult(reader, p.Settings.EntryPointStage, start, tags...)
}

// BuildStageResult checks the requested stage against the exact target's
// component catalog. The editor snapshot may be stale or debug-only.
func (p *Project) BuildStageResult(reader content_archive.FileReader, stage string, start func(string) error, tags ...string) (BuildResult, error) {
	return p.BuildStageTo(reader, stage, "", start, tags...)
}

// BuildStageTo publishes the desktop executable and any release archive in
// outputDir. An empty outputDir selects the project's usual build folder.
func (p *Project) BuildStageTo(reader content_archive.FileReader, stage, outputDir string, start func(string) error, tags ...string) (BuildResult, error) {
	crashreport.Breadcrumb("Building desktop game")
	// Only plain desktop debug uses the inspector's exact build tags.
	// Serialize publication with focus scans, and notify after releasing
	// buildMu just as ReadSourceCode does.
	refresh := len(tags) == 1 && tags[0] == "debug"
	var updated []codegen.GeneratedType
	if refresh {
		p.readCodeMu.Lock()
		defer p.readCodeMu.Unlock()
		defer func() {
			if updated != nil {
				p.OnEntityDataUpdated.Execute(updated)
			}
		}()
	}
	p.buildMu.Lock()
	defer p.buildMu.Unlock()
	if err := p.cacheDatabase.CheckConversions(); err != nil {
		return BuildResult{}, err
	}
	bindings, err := p.prepareBindings(tags, gobuild.Environment())
	if err != nil {
		return BuildResult{}, err
	}
	if stage != "" {
		if err := p.validateStageReferences(stage, bindings); err != nil {
			return BuildResult{}, err
		}
	}
	result, err := p.buildOutputs(reader, &bindings, outputDir, start, tags...)
	if err == nil && refresh {
		updated = p.replaceBindings(bindings)
	}
	return result, err
}

// Discover again for the exact target before both packaging and compilation.
// A cached inspector snapshot may be stale or include debug-only components.
func (p *Project) prepareBindings(tags, env []string) ([]codegen.GeneratedType, error) {
	if err := p.Settings.CrashReporting.Validate(); err != nil {
		return nil, fmt.Errorf("crash reporting: %w", err)
	}
	if p.Settings.CrashReporting.Destination != "" {
		if _, err := p.fileSystem.ReadEngineFile("engine/systems/crashreport/report.go"); err != nil {
			return nil, errors.New("crash reporting requires an updated runtime SDK")
		}
	}
	if err := p.CheckEngineCompatibility(); err != nil {
		return nil, err
	}
	if p.fileSystem.Exists(project_file_system.EngineConfigFile) {
		cfg, err := p.EngineConfig()
		if err != nil {
			return nil, err
		}
		// Open and SetEngine have already verified the SDK. Reuse that
		// root so Play does not hash the entire runtime on each build.
		root, err := p.fileSystem.EngineRoot()
		if err != nil {
			return nil, err
		}
		if err := p.useEngine(cfg, root); err != nil {
			return nil, err
		}
	} else if err := p.writeProjectTitle(); err != nil {
		return nil, err
	}
	if err := p.cacheDatabase.GenerateUIBindings(&p.fileSystem); err != nil {
		return nil, fmt.Errorf("generate UI bindings: %w", err)
	}
	data, err := p.discoverEntityData(tags, env)
	if err != nil {
		return nil, fmt.Errorf("discover game components: %w", err)
	}
	for _, g := range data {
		if _, err := validatedComponentSchema(g); err != nil {
			return nil, err
		}
	}
	if err := p.fileSystem.WriteDataBindingRegistryInit(data); err != nil {
		return nil, fmt.Errorf("write data binding registry: %w", err)
	}
	return data, nil
}

func (p *Project) compileTo(output, revision string, tags ...string) error {
	defer tracing.NewRegion("Project.CompileWithTags").End()
	tags = gobuild.WithPrecision(tags)
	args := []string{"build", "-o", output}
	if len(tags) > 0 {
		tagList := strings.Join(tags, ",")
		slog.Info("compiling the project with tags", "tags", tagList)
		args = append(args, fmt.Sprintf("-tags=%s", tagList))
	} else {
		slog.Info("compiling the project")
	}
	var ldflags []string
	if p.Settings.useD3D12() {
		// The Go linker silently ignores -X for an absent variable.
		if _, err := p.fileSystem.ReadEngineFile("rendering/backend_selection.go"); err != nil {
			return fmt.Errorf("D3D12 requires a runtime SDK with project renderer selection. Update the SDK or select Vulkan in Settings → Project → General: %w", err)
		}
		ldflags = append(ldflags, "-X", "kaijuengine.com/rendering.defaultBackend="+p.Settings.Renderer)
	}
	if !slices.Contains(tags, "debug") {
		ldflags = append(ldflags, "-s", "-w")
	}
	if revision != "" && p.Settings.CrashReporting.Destination != "" {
		ldflags = append(ldflags, "-X", "kaijuengine.com/engine/systems/crashreport.Revision="+revision)
	}
	if len(ldflags) != 0 {
		args = append(args, "-ldflags="+strings.Join(ldflags, " "))
	}
	args = append(args, "./src")
	cmd := gobuild.Command(args...)
	cmd.Env = p.buildEnvironment(cmd.Env)
	cmd.Dir = p.fileSystem.Name()
	var stderr, stdout bytes.Buffer
	cmd.Stderr, cmd.Stdout = &stderr, &stdout
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("compile: %w\n%s%s", err, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(output); err != nil {
		return fmt.Errorf("publish game executable: %w", err)
	}
	return nil
}

func (p *Project) packagePath() string {
	return filepath.Join(p.fileSystem.FullPath(project_file_system.ProjectBuildFolder), "game.dat")
}

// StageSaved updates the startup stage only when none was chosen.
func (p *Project) StageSaved(id string) error {
	if id == "" {
		return errors.New("a saved stage must have an ID")
	}
	previous := p.Settings
	p.Settings.EditorSettings.LatestOpenStage = id
	if p.Settings.EntryPointStage == "" {
		p.Settings.EntryPointStage = id
	}
	if err := p.Settings.Save(&p.fileSystem); err != nil {
		p.Settings = previous
		return fmt.Errorf("save stage settings: %w", err)
	}
	return p.PackageDebug()
}

func (p *Project) PackageDebug() error {
	return p.cacheDatabase.WriteDebugIndex(&p.fileSystem, stages.EntryPointAssetKey, p.Settings.EntryPointStage)
}

func (p *Project) Package(reader content_archive.FileReader) error {
	return p.packageTo(reader, p.EntityData(), p.packagePath(), p.buildDXIL())
}

func (p *Project) packageTo(reader content_archive.FileReader, bindings []codegen.GeneratedType, outPath string, includeDXIL bool) error {
	return p.packageTarget(reader, bindings, outPath, archiveTarget{dxil: includeDXIL})
}

type archiveTarget struct {
	dxil, web    bool
	development  bool
	platform     string
	variants     *[]webPart
	geometry     *webGeometrySources
	debugConsole bool
}

func (p *Project) packageTarget(reader content_archive.FileReader, bindings []codegen.GeneratedType, outPath string, target archiveTarget) error {
	defer tracing.NewRegion("Project.Package").End()
	if err := p.fileSystem.CheckStockCompatibility(); err != nil {
		return err
	}
	byID := bindingsByID(bindings)
	toc := content_database.TableOfContents{}
	materials := &archiveMaterials{web: target.web, reader: reader, programs: map[string][]byte{}, embedded: map[string][]byte{}}
	motions := map[string][]byte{}
	keep, err := stockFiles(&p.fileSystem)
	if err != nil {
		return err
	}
	if _, ok := keep["console.html"]; target.debugConsole && !ok {
		return errors.New("debug build requires console.html in database/stock")
	}
	allReferencedContent, err := p.collectContent(materials, motions, keep, target.debugConsole)
	if err != nil {
		return err
	}
	files := make([]content_archive.SourceContent, 0, len(allReferencedContent))
	if target.dxil {
		products, err := p.cookDXIL(allReferencedContent, materials.programs)
		if err != nil {
			return err
		}
		for _, key := range slices.Sorted(maps.Keys(products)) {
			files = append(files, content_archive.SourceContent{Key: key, RawData: products[key]})
		}
	}
	plans := map[string]*animation.Plan{}
	loadClip := func(id string) (*animation.Plan, error) {
		if plan := plans[id]; plan != nil {
			return plan, nil
		}
		return nil, fmt.Errorf("missing animation asset %q in archive", id)
	}
	aliases := map[string]string{}
	embedded := map[string]bool{}
	profiles, err := lighting.ReadProject(&p.fileSystem)
	if err != nil {
		return err
	}
	lights := profiles
	lights.GIBakes = nil
	giAssets := map[string]bool{}
	platform := target.platform
	if target.web {
		platform = "js"
	} else if platform == "" {
		platform = runtime.GOOS
	}
	var webTextures []int
	for i := range allReferencedContent {
		relPath := allReferencedContent[i].ContentPath()
		sc := content_archive.SourceContent{
			Key:      allReferencedContent[i].Id(),
			FullPath: filepath.Join(p.fileSystem.FullPath(relPath)),
		}
		switch allReferencedContent[i].Config.Type {
		case "RVT":
			raw, err := content_database.PackageRVTBake(&p.fileSystem, sc.Key)
			if err != nil {
				return err
			}
			if raw != nil {
				files = append(files, content_archive.SourceContent{Key: vt.BakeKey(sc.Key), RawData: raw})
			}
		case "Texture":
			if cc := allReferencedContent[i]; cc.Config.VirtualTexture != "" {
				product, err := content_database.VirtualTexturePath(&p.fileSystem, cc)
				if err != nil {
					return fmt.Errorf("package streaming virtual texture %s: %w", cc.Path, err)
				}
				key := vt.AssetKey(sc.Key)
				files = append(files, content_archive.SourceContent{Key: key, FullPath: p.fileSystem.FullPath(product)})
				aliases[vt.AssetKey(cc.Path)] = key
				aliases[vt.AssetKey(strings.TrimPrefix(cc.Path, "Content/"))] = key
			}
			if target.web {
				webTextures = append(webTextures, len(files))
			}
		case (content_database.Motion{}).TypeName():
			sc.RawData = motions[sc.Key]
		case (content_database.SVG{}).TypeName():
			// An external editor may have replaced the source since discovery.
			// Ship exactly the snapshot that passed validation.
			doc, err := content_database.ReadSVG(&p.fileSystem, relPath)
			if err != nil {
				return fmt.Errorf("package SVG %s: %w", relPath, err)
			}
			sc.RawData = doc.Source()
		case "Shader":
			if target.web {
				sc.RawData, err = p.webShader(relPath)
				if err != nil {
					return fmt.Errorf("cook WebGPU shader %s: %w", relPath, err)
				}
			}
		case "Material":
			sc.RawData = materials.programs[sc.Key]
			if len(sc.RawData) > 0 {
				for _, key := range materials.references[sc.Key] {
					if raw, ok := materials.embedded[key]; ok && !embedded[key] {
						files = append(files, content_archive.SourceContent{Key: key, RawData: raw})
						embedded[key] = true
					}
				}
			}
		case (content_database.Stage{}).TypeName(), (content_database.Template{}).TypeName():
			template := allReferencedContent[i].Config.Type == "Template"
			if !template {
				// Package the same snapshot from which navigation was cooked.
				sc.RawData, err = p.fileSystem.ReadFile(relPath)
				if err != nil {
					return err
				}
				gi, err := content_database.PackageGI(&p.fileSystem, sc.Key, platform, sc.RawData, profiles)
				if err != nil {
					if !target.development {
						return err
					}
					slog.Warn("Development archive uses live lighting", "stage", sc.Key, "reason", err)
				} else if gi != nil {
					bake := profiles.GIFor(sc.Key, platform)
					if lights.GIBakes == nil {
						lights.GIBakes = make(map[string]*lighting.GIBake)
					}
					lights.GIBakes[sc.Key+"@"+platform] = bake
					if key := bake.AssetKey(); !giAssets[key] {
						files = append(files, content_archive.SourceContent{Key: key, RawData: gi})
						giAssets[key] = true
					}
				}
				products, err := p.cacheDatabase.NavigationProducts(&p.fileSystem, sc.Key, sc.RawData)
				if err != nil {
					return fmt.Errorf("bake navigation %s: %w", relPath, err)
				}
				for key, raw := range products {
					files = append(files, content_archive.SourceContent{Key: key, RawData: raw})
				}
			}
			sc.CustomSerializer = func(reader content_archive.FileReader, raw []byte) ([]byte, error) {
				return byID.serializeHierarchy(reader, raw, loadClip, template)
			}
		case (content_database.Animation{}).TypeName():
			// Freeze the exact clip checked by the Stage serializer, even if
			// an external edit races the final archive write.
			sc.RawData, err = p.fileSystem.ReadFile(relPath)
			if err != nil {
				return err
			}
			plan, err := animation.Decode(sc.RawData)
			if err == nil {
				err = ValidateAnimationProperties(plan, ComponentBindings(bindings).ComponentSchema)
			}
			if err != nil {
				return fmt.Errorf("package animation %s: %w", relPath, err)
			}
			plans[sc.Key] = plan
		case toc.TypeName():
			sc.CustomSerializer = toc.ArchiveSerializer
		}
		files = append(files, sc)
		// Preserve the original product for source queries and legacy draws.
		// Ship independently addressable groups for the streaming draw path.
		if allReferencedContent[i].Config.Type == (content_database.Mesh{}).TypeName() {
			raw, err := p.fileSystem.ReadFile(relPath)
			if err != nil {
				return err
			}
			if !kaiju_mesh.IsGLB(raw) {
				continue
			}
			var source *webMeshSource
			if target.geometry != nil {
				source = target.geometry.add(sc.Key)
			}
			if !bytes.Contains(raw, []byte(vg.BlobFormat)) {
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
				mesh.VirtualizedGeometry.ArchiveEntriesWithRemap(ref, uint32(section), mesh.Verts, func(key string, data []byte, remap []uint32) {
					if source != nil && len(remap) > 0 {
						source.pages[section] = append(source.pages[section], webPageSource{key, slices.Clone(remap)})
					}
					files = append(files, content_archive.SourceContent{Key: key, RawData: data})
				})
			}
		}
	}
	for _, cc := range allReferencedContent {
		if cc.Filter() != "" {
			aliases["#filter/"+cc.Id()] = cc.Filter()
		}
		if meta := cc.TextureMetaJSON(); meta != "" {
			aliases["#texturemeta/"+cc.Id()] = meta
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
	lightData, err := json.Marshal(lights)
	if err != nil {
		return err
	}
	files = append(files, content_archive.SourceContent{Key: lighting.AssetKey, RawData: lightData})
	if _, err := p.Settings.Display.Parse(); err != nil {
		return err
	}
	if p.Settings.Display != (display.Settings{}) {
		data, err := json.Marshal(p.Settings.Display)
		if err != nil {
			return err
		}
		files = append(files, content_archive.SourceContent{Key: display.AssetKey, RawData: data})
	}
	if ppu := p.Settings.PixelsPerUnit; ppu != 0 {
		if !textures.ValidPPU(ppu) {
			return fmt.Errorf("invalid pixels per unit: %v", ppu)
		}
		data, err := json.Marshal(ppu)
		if err != nil {
			return err
		}
		files = append(files, content_archive.SourceContent{Key: textures.ProjectPPUKey, RawData: data})
	}
	geometry := p.Settings.VirtualizedGeometry.Normalized()
	geometrySettings, err := json.Marshal(geometry)
	if err != nil {
		return err
	}
	files = append(files, content_archive.SourceContent{Key: vg.SettingsKey, RawData: geometrySettings})
	packedStock := 0
	for _, name := range slices.Sorted(maps.Keys(keep)) {
		if !keep[name] {
			continue
		}
		packedStock++
		if target.web {
			// Font atlases have matching metrics. Keep unrelated stock PNGs
			// intact for callers that read their original file format.
			stem, png := strings.CutSuffix(name, ".png")
			if strings.HasSuffix(name, ".strikes.zip") || png && p.fileSystem.Exists(filepath.Join(project_file_system.StockFolder, stem+".bin")) {
				webTextures = append(webTextures, len(files))
			}
		}
		files = append(files, content_archive.SourceContent{
			Key:      name,
			FullPath: p.fileSystem.FullPath(filepath.Join(project_file_system.StockFolder, name)),
		})
	}
	slog.Info("Release dependencies", "project", len(allReferencedContent), "stock", packedStock, "stockPruned", len(keep)-packedStock)
	files = append(files, content_archive.SourceContent{
		Key:     stages.EntryPointAssetKey,
		RawData: []byte(p.Settings.EntryPointStage),
	})
	if err = p.prepareTextures(files, allReferencedContent, target, webTextures, outPath); err != nil {
		return err
	}
	err = content_archive.CreateArchiveFromFiles(materials, outPath,
		files, []byte(p.Settings.ArchiveEncryptionKey))
	if err != nil {
		slog.Error("failed to package game content", "error", err)
	} else {
		slog.Info("successfully packaged game content", "path", outPath)
	}
	return err
}

// BuildGame runs the same checked build for Play, Play Current Stage and Build.
func (p *Project) BuildGame(mode GameBuildMode, reader content_archive.FileReader, play bool, args ...string) error {
	var tags []string
	switch mode {
	case GameBuildModeDebug:
		tags = []string{"debug"}
	case GameBuildModeRelease:
	default:
		return fmt.Errorf("invalid game build mode %d", mode)
	}
	var start func(string) error
	if play {
		start = func(path string) error { _, err := p.StartGame(path, args...); return err }
	}
	return p.BuildDesktop(reader, start, tags...)
}

func (p *Project) StartGame(path string, args ...string) (int, error) {
	defer tracing.NewRegion("Project.startGame").End()
	cmd := exec.Command(path, args...)
	cmd.Dir = p.fileSystem.Name()
	ConfigureGameRenderer(cmd)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return 0, fmt.Errorf("open game stderr: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("start game: %w", err)
	}
	go monitorGame(cmd, stderr)
	return cmd.Process.Pid, nil
}

func monitorGame(cmd *exec.Cmd, stderr io.Reader) {
	scanner := bufio.NewScanner(stderr)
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
		io.Copy(io.Discard, stderr)
	}
	if err := cmd.Wait(); err != nil {
		slog.Error("process exited with error", "error", err)
	}
}

func (p *Project) ReadSourceCode() {
	defer tracing.NewRegion("Project.ReadSourceCode").End()
	// A creation request during a focus scan must include the new script.
	p.readCodeMu.Lock()
	defer p.readCodeMu.Unlock()
	slog.Info("reading through project code to find bindable data")
	p.buildMu.Lock()
	data, err := p.inspectorBindings()
	if err != nil {
		slog.Error("failed to refresh entity data", "error", err)
		if p.EntityData() != nil {
			p.buildMu.Unlock()
			return
		}
	}
	data = p.replaceBindings(data)
	p.buildMu.Unlock()
	slog.Info("completed reading through code for bindable data", "count", len(data))
	p.OnEntityDataUpdated.Execute(data)
}

// LoadBuiltInBindings gives a newly created blank project its initial
// inspector types without waiting for Go to load the SDK dependency graph.
func (p *Project) LoadBuiltInBindings() {
	p.replaceBindings([]codegen.GeneratedType{
		codegen.GeneratedTypeFromValue(engine_entity_data_audio.MusicBindingKey(), engine_entity_data_audio.PlayMusicEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_audio.SoundBindingKey(), engine_entity_data_audio.PlaySoundEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_skin_animation.BindingKey(), engine_entity_data_skin_animation.SkinAnimationEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_sprite.BindingKey(), engine_entity_data_sprite.SpriteEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_tween_transform.BindingKey(), engine_entity_data_tween_transform.TweenTransformEntityData{}),
	})
}

// A focus-triggered scan can overlap a stage load or build. Never expose
// a half-populated registry or reuse a previous snapshot's array.
func (p *Project) replaceBindings(data []codegen.GeneratedType) []codegen.GeneratedType {
	p.entityDataMu.Lock()
	defer p.entityDataMu.Unlock()
	p.entityData = data
	p.ensureBuiltInEntityDataBindings()
	p.entityDataMap = bindingsByID(p.entityData)
	return p.entityData
}

var componentPackages = []string{"kaijuengine.com/engine_entity_data/...", "./src/..."}

func (p *Project) discoverEntityData(tags, env []string) ([]codegen.GeneratedType, error) {
	return codegen.Discover(p.fileSystem.Name(), componentPackages, tags, p.buildEnvironment(env))
}

func (p *Project) ensureBuiltInEntityDataBindings() {
	builtIns := []codegen.GeneratedType{
		codegen.GeneratedTypeFromValue(pod.QualifiedNameForLayout(gameplay.StageReference{}), gameplay.StageReference{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_camera.BindingKey(), engine_entity_data_camera.CameraEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_light.BindingKey(), engine_entity_data_light.LightEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_light.GIContributionKey(), engine_entity_data_light.GIContribution{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_light.GIVolumeKey(), engine_entity_data_light.GIVolume{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_material.BindingKey(), engine_entity_data_material.MaterialResponse{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_material.SpatialMeshKey(), engine_entity_data_material.SpatialMesh{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_material.TerrainVTKey(), engine_entity_data_material.TerrainVT{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_material.RVTVolumeKey(), engine_entity_data_material.RVTVolume{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_effect.BindingKey(), engine_entity_data_effect.EffectEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_motion.BindingKey(), engine_entity_data_motion.MotionEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_sprite.BindingKey(), engine_entity_data_sprite.SpriteEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_physics.BindingKey(), engine_entity_data_physics.Box3DBodyEntityData{}),
		codegen.GeneratedTypeFromValue(engine_entity_data_tween_transform.TimelineBindingKey(), engine_entity_data_tween_transform.TimelineEntityData{}),
	}
	builtIns = append(builtIns, animationTypes...)
	for _, binding := range navdata.Bindings() {
		builtIns = append(builtIns, codegen.GeneratedTypeFromValue(pod.QualifiedNameForLayout(binding), binding))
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
	p.buildMu.Lock()
	defer p.buildMu.Unlock()
	config, err := p.EngineConfig()
	if err != nil {
		return err
	}
	if config.Mode == "managed" {
		config.Version = ""
	} else if err := p.fileSystem.CheckLightingRuntime(); err != nil {
		// An upgrade preserves custom and embedded sources. Do not leave
		// their existing games with stock shaders they cannot load.
		return err
	} else if err := p.fileSystem.CheckUIRefresh(config, ""); err != nil {
		return err
	}
	if err := p.configureEngine(config, true); err != nil {
		return err
	}
	return p.fileSystem.RefreshStock()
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
		[]string{project_file_system.ProjectConfigFile, project_file_system.EngineConfigFile,
			project_file_system.ProjectWorkFile, project_file_system.ProjectWorkFile + ".sum", gameConfigFile, ".git"},
		[]string{"build", "kaiju", ".kaiju", ".git"},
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
	stat, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !stat.IsDir() {
		return fmt.Errorf("the supplied path '%s' is a file", path)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Errorf("failed to check the path '%s' for existing files: %w", path, err)
	}
	for _, entry := range entries {
		if entry.Name() != ".git" || !entry.IsDir() {
			return fmt.Errorf("the specified path '%s' is not empty", path)
		}
	}
	return nil
}
