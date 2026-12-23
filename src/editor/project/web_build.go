package project

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/internal/gobuild"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets/content_archive"
)

//go:embed web/index.html
var webPage string

//go:embed web/main.js
var webLoader []byte

// BuildWeb shares discovery, Stage validation and release packaging with desktop.
// The browser target never changes the project's native renderer preference.
func (p *Project) BuildWeb(reader content_archive.FileReader) (BuildResult, error) {
	p.buildMu.Lock()
	defer p.buildMu.Unlock()
	var result BuildResult
	if p.Settings.EntryPointStage == "" {
		return result, errors.New("save an entry point stage before exporting")
	}
	if err := p.cacheDatabase.CheckConversions(); err != nil {
		return result, err
	}
	if _, err := p.fileSystem.ReadEngineFile("rendering/textures/webp.go"); err != nil {
		return result, fmt.Errorf("web builds require a WebGPU runtime. Update the SDK in File → Project engine: %w", err)
	}
	env := append(gobuild.Environment(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	bindings, err := p.prepareBindings(nil, env)
	if err != nil {
		return result, err
	}
	if err = p.validateStageReferences(p.Settings.EntryPointStage, bindings); err != nil {
		return result, err
	}
	revision, err := p.buildRevision()
	if err != nil {
		return result, err
	}
	if err = p.fileSystem.MkdirAll(pfs.ProjectBuildFolder, 0755); err != nil {
		return result, err
	}
	dir, err := filepath.Abs(p.fileSystem.FullPath(pfs.ProjectBuildFolder))
	if err != nil {
		return result, err
	}
	tmp, err := os.MkdirTemp(dir, ".kaiju-web-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(tmp)
	cmd := gobuild.Command("build", "-trimpath", "-ldflags=-s -w", "-tags="+strings.Join(gobuild.WithPrecision(nil), ","), "-o", filepath.Join(tmp, "game.wasm"), "./src")
	cmd.Dir, cmd.Env = p.fileSystem.Name(), p.buildEnvironment(env)
	slog.Info("Building WebAssembly game")
	if log, err := cmd.CombinedOutput(); err != nil {
		return result, fmt.Errorf("compile web game: %w\n%s", err, log)
	}
	// Query the project toolchain. The editor can run with a different Go version.
	root := gobuild.Command("env", "GOROOT")
	root.Dir, root.Env = cmd.Dir, cmd.Env
	goroot, err := root.Output()
	if err != nil {
		return result, fmt.Errorf("locate Go WASM runtime: %w", err)
	}
	support, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(goroot)), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return result, err
	}
	if err = writeWebPage(tmp, p.Settings.Name, support); err != nil {
		return result, err
	}
	if err = p.packageTarget(reader, bindings, filepath.Join(tmp, "game.dat"), archiveTarget{web: true}); err != nil {
		return result, fmt.Errorf("web content: %w", err)
	}
	for _, name := range []string{"game.wasm", "game.dat"} {
		if err := compressWebFile(filepath.Join(tmp, name)); err != nil {
			return result, fmt.Errorf("compress %s: %w", name, err)
		}
	}
	if now, err := p.buildRevision(); err != nil {
		return result, err
	} else if now != revision {
		return result, errors.New("project changed during web export, retry with the latest content")
	}
	out := filepath.Join(dir, "web")
	if err = publishWeb(tmp, out); err != nil {
		return result, err
	}
	slog.Info("Web game exported. Serve this folder on localhost or HTTPS", "path", out)
	return BuildResult{Executable: filepath.Join(out, "game.wasm.gz"), Archive: filepath.Join(out, "game.dat.gz"), Revision: revision}, nil
}

// Compress in staging, leaving both the game archive and the Go linker unchanged.
func compressWebFile(path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.Create(path + ".gz")
	if err != nil {
		return err
	}
	z := gzip.NewWriter(dst)
	_, err = io.Copy(z, src)
	return errors.Join(err, z.Close(), dst.Close())
}

func writeWebPage(dir, title string, support []byte) error {
	page, err := template.New("index").Parse(webPage)
	if err != nil {
		return err
	}
	var html bytes.Buffer
	if err = page.Execute(&html, title); err != nil {
		return err
	}
	for name, data := range map[string][]byte{"index.html": html.Bytes(), "main.js": webLoader, "wasm_exec.js": support} {
		if err = os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

// Only replace our outputs, leaving user hosting configuration intact.
func publishWeb(tmp, out string) error {
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	names := []string{"game.dat.gz", "game.wasm.gz", "wasm_exec.js", "main.js", "index.html"}
	var saved, published []string
	rollback := func(err error) error {
		for _, n := range published {
			err = errors.Join(err, os.Remove(filepath.Join(out, n)))
		}
		for _, n := range saved {
			err = errors.Join(err, os.Rename(filepath.Join(tmp, "old-"+n), filepath.Join(out, n)))
		}
		return err
	}
	// Retire uncompressed outputs from older exports under the same rollback.
	for _, n := range append(names, "game.dat", "game.wasm") {
		path := filepath.Join(out, n)
		if info, err := os.Lstat(path); err == nil {
			if !info.Mode().IsRegular() {
				return rollback(fmt.Errorf("cannot replace %s", path))
			}
			if err = os.Rename(path, filepath.Join(tmp, "old-"+n)); err != nil {
				return rollback(err)
			}
			saved = append(saved, n)
		} else if !errors.Is(err, os.ErrNotExist) {
			return rollback(err)
		}
	}
	for _, n := range names {
		if err := os.Rename(filepath.Join(tmp, n), filepath.Join(out, n)); err != nil {
			return rollback(err)
		}
		published = append(published, n)
	}
	return nil
}
