package project

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/project/compression"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/rendering/lighting"
)

type BuildResult struct {
	Executable, Archive, Revision string
}

// Identify the saved project inputs independently of build mode, timestamps,
// converted assets and target-specific generated Go bindings.
func (p *Project) buildRevision() (string, error) {
	h := sha256.New()
	root := p.fileSystem.FS()
	imported, err := p.cacheDatabase.SourceHashes(&p.fileSystem)
	if err != nil {
		return "", err
	}
	for _, dir := range []string{pfs.ProjectCodeFolder, pfs.ContentFolder, pfs.SrcFolder, pfs.EngineConfigFile, pfs.ProjectConfigFile, compression.SettingsPath, lighting.ProjectPath, pfs.ProjectWorkFile, "go.work.sum", "go.mod", "go.sum"} {
		err := fs.WalkDir(root, dir, func(name string, d fs.DirEntry, err error) error {
			if name == dir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if !d.Type().IsRegular() || name == pfs.EntityDataBindingInit {
				return nil
			}
			if digest := imported[name]; digest != "" {
				fmt.Fprintf(h, "%s\x00%s\n", name, digest)
				return nil
			}
			f, err := root.Open(name)
			if err != nil {
				return err
			}
			defer f.Close()
			digest := sha256.New()
			if _, err := io.Copy(digest, f); err != nil {
				return fmt.Errorf("hash %s: %w", name, err)
			}
			fmt.Fprintf(h, "%s\x00%x\n", name, digest.Sum(nil))
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("read build inputs: %w", err)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (p *Project) buildFolder(outputDir string) (string, error) {
	if outputDir == "" {
		if err := p.fileSystem.MkdirAll(pfs.ProjectBuildFolder, 0755); err != nil {
			return "", fmt.Errorf("prepare game build folder: %w", err)
		}
		outputDir = p.fileSystem.FullPath(pfs.ProjectBuildFolder)
	}
	return filepath.Abs(outputDir)
}

// A nil bindings pointer requests compilation only. Stage the executable and
// its matching archive on the destination volume until both have succeeded.
func (p *Project) buildOutputs(reader content_archive.FileReader, bindings *[]codegen.GeneratedType, outputDir string, start func(string) error, tags ...string) (BuildResult, error) {
	var result BuildResult
	dir, err := p.buildFolder(outputDir)
	if err != nil {
		return result, err
	}
	temp, err := os.MkdirTemp(dir, ".kaiju-build-")
	if err != nil {
		return result, fmt.Errorf("prepare game build: %w", err)
	}
	defer os.Remove(temp)
	name := "game"
	if slices.Contains(tags, "ai_driver") {
		name = "game-instrumented"
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	output := filepath.Join(temp, name)
	archive := filepath.Join(temp, "game.dat")
	defer os.Remove(output)
	defer os.Remove(archive)
	debug := slices.Contains(tags, "debug")
	var revision string
	var packaged chan error
	if bindings != nil {
		revision, err = p.buildRevision()
		if err != nil {
			return result, err
		}
		packaged = make(chan error, 1)
		go func() {
			if debug {
				packaged <- p.packageDebugBuild(reader)
			} else {
				packaged <- p.packageTo(reader, *bindings, archive, p.buildDXIL())
			}
		}()
	}
	err = p.compileTo(output, revision, tags...)
	if packaged != nil {
		if packageErr := <-packaged; packageErr != nil {
			err = errors.Join(err, fmt.Errorf("package game content: %w", packageErr))
		}
	}
	if err != nil {
		return result, err
	}
	// Registry inspection runs game initializers, so only use it on launch.
	if start != nil && debug {
		if err := p.verifyCompiledBindings(output, *bindings); err != nil {
			return result, fmt.Errorf("verify game component registry: %w", err)
		}
	}
	if bindings != nil {
		now, err := p.buildRevision()
		if err != nil {
			return result, err
		}
		if now != revision {
			return result, errors.New("project changed during build, retry with the latest content")
		}
	}
	path := filepath.Join(dir, name)
	if bindings == nil || debug {
		archive = ""
	}
	destination := filepath.Join(dir, "game.dat")
	if err := publishDesktop(output, path, archive, destination); err != nil {
		return result, err
	}
	result.Executable, result.Revision = path, revision
	if archive != "" {
		result.Archive = destination
	}
	if start != nil {
		return result, start(path)
	}
	return result, nil
}

func (p *Project) packageDebugBuild(reader content_archive.FileReader) error {
	if id := p.Settings.EntryPointStage; id != "" {
		stage, err := p.cacheDatabase.Read(id)
		if err != nil || stage.Missing || stage.Config.Type != "Stage" {
			return fmt.Errorf("missing entry stage %s", id)
		}
	}
	// Use release reachability rules for deleted sources. Unused tombstones
	// stay available for relinking without blocking the developer's next run.
	for _, cc := range p.cacheDatabase.List() {
		if cc.Missing {
			if _, err := p.collectMaterials(&archiveMaterials{reader: reader, programs: map[string][]byte{}, embedded: map[string][]byte{}}); err != nil {
				return err
			}
			break
		}
	}
	if p.buildDXIL() {
		if err := p.cacheDatabase.CheckConversions(); err != nil {
			return err
		}
		products, err := p.cookDXIL(p.cacheDatabase.List(), nil)
		if err != nil {
			return err
		}
		return p.cacheDatabase.WriteDebugIndexWithProducts(&p.fileSystem, stages.EntryPointAssetKey, p.Settings.EntryPointStage, products)
	}
	return p.PackageDebug()
}

func publishDesktop(output, path, archive, destination string) error {
	backup := filepath.Join(filepath.Dir(output), "previous.dat")
	hadArchive := false
	if archive != "" {
		if info, err := os.Lstat(destination); err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("cannot replace archive %s", destination)
			}
			if err := os.Rename(destination, backup); err != nil {
				return fmt.Errorf("back up game archive: %w", err)
			}
			hadArchive = true
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.Rename(archive, destination); err != nil {
			if hadArchive {
				err = errors.Join(err, os.Rename(backup, destination))
			}
			return fmt.Errorf("publish game archive: %w", err)
		}
	}
	if err := os.Rename(output, path); err != nil {
		if hadArchive {
			err = errors.Join(err, os.Rename(backup, destination))
		} else if archive != "" {
			err = errors.Join(err, os.Remove(destination))
		}
		return fmt.Errorf("publish game executable: %w", err)
	}
	if hadArchive {
		os.Remove(backup)
	}
	return nil
}
