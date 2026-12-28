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
	"regexp"
	"strings"

	"kaijuengine.com/editor/internal/gobuild"
	"kaijuengine.com/engine/assets/content_archive"
)

//go:embed web/index.html
var webPage string

//go:embed web/main.js
var webLoader []byte

//go:embed web/geometry.js
var webGeometryDecoder []byte

// BuildWeb shares discovery, Stage validation and release packaging with desktop.
// The browser target never changes the project's native renderer preference.
func (p *Project) BuildWeb(reader content_archive.FileReader) (BuildResult, error) {
	return p.BuildWebTo(reader, "")
}

// BuildWebTo exports directly into outputDir, defaulting to build/web.
func (p *Project) BuildWebTo(reader content_archive.FileReader, outputDir string) (BuildResult, error) {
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
	dir, err := p.buildFolder(outputDir)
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
	var variants []webPart
	var sources webGeometrySources
	target := archiveTarget{web: true, variants: &variants}
	// The filter operates on exact GLB and page bytes. Do not expose or
	// transform the contents of keyed archives in the web launcher.
	if p.Settings.ArchiveEncryptionKey == "" {
		target.geometry = &sources
	}
	archive := filepath.Join(tmp, "game.dat")
	if err = p.packageTarget(reader, bindings, archive, target); err != nil {
		return result, fmt.Errorf("web content: %w", err)
	}
	wasm, err := os.Open(filepath.Join(tmp, "game.wasm"))
	if err != nil {
		return result, err
	}
	wasmBytes, err := compressWebFile(filepath.Join(tmp, "game.wasm.gz"), wasm)
	wasm.Close()
	if err != nil {
		return result, fmt.Errorf("compress game.wasm: %w", err)
	}
	parts, geometry, err := sources.split(tmp, p.Settings.EffectiveWebChunkSizeMB())
	if err != nil {
		return result, fmt.Errorf("split game.dat: %w", err)
	}
	parts = append(parts, variants...)
	if err = writeWebPage(tmp, webPageData{Title: p.Settings.Name, WasmBytes: wasmBytes, Parts: parts, Geometry: geometry}, support); err != nil {
		return result, err
	}
	if now, err := p.buildRevision(); err != nil {
		return result, err
	} else if now != revision {
		return result, errors.New("project changed during web export, retry with the latest content")
	}
	out := dir
	if outputDir == "" {
		out = filepath.Join(dir, "web")
	}
	if err = publishWeb(tmp, out, parts, outputDir == ""); err != nil {
		return result, err
	}
	slog.Info("Web game exported. Serve this folder on localhost or HTTPS", "path", out)
	return BuildResult{Executable: filepath.Join(out, "game.wasm.gz"), Archive: filepath.Join(out, parts[0].Name), Revision: revision}, nil
}

type webPageData struct {
	Title     string
	WasmBytes int64
	Parts     []webPart
	Geometry  *webGeometry
}

type webPart struct {
	Name  string
	Bytes int64 // Decoded length, independent of the host's Content-Encoding.
}

// Independently compressed ranges let the browser decode directly into the
// original archive, even on hosts that automatically decode gzip responses.
func splitWebArchive(dir string, chunkMB uint32) ([]webPart, error) {
	return splitWebArchiveInto(filepath.Join(dir, "game.dat"), dir, chunkMB)
}

func splitWebArchiveInto(path, dir string, chunkMB uint32) ([]webPart, error) {
	src, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	limit := int64(chunkMB) * 1_000_000
	// Leave room for DEFLATE block headers on already compressed assets.
	stride := limit - limit/1000
	if stride == 0 || info.Size() == 0 {
		return nil, errors.New("empty archive or zero chunk size")
	}
	var parts []webPart
	for remaining := info.Size(); remaining > 0; {
		name := "game.dat.gz"
		if info.Size() > stride {
			name = fmt.Sprintf("game.dat.%03d.gz", len(parts))
		}
		path := filepath.Join(dir, name)
		size := min(stride, remaining)
		n, err := compressWebFile(path, io.LimitReader(src, size))
		if err != nil {
			return nil, err
		}
		if n != size {
			return nil, io.ErrUnexpectedEOF
		}
		if file, err := os.Stat(path); err != nil {
			return nil, err
		} else if file.Size() > limit {
			return nil, fmt.Errorf("%s exceeds %d MB", name, chunkMB)
		}
		parts = append(parts, webPart{name, size})
		remaining -= size
	}
	return parts, nil
}

func compressWebFile(path string, src io.Reader) (int64, error) {
	dst, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	z := gzip.NewWriter(dst)
	n, err := io.Copy(z, src)
	return n, errors.Join(err, z.Close(), dst.Close())
}

func writeWebPage(dir string, data webPageData, support []byte) error {
	page, err := template.New("index").Parse(webPage)
	if err != nil {
		return err
	}
	var html bytes.Buffer
	if err = page.Execute(&html, data); err != nil {
		return err
	}
	loader := webLoader
	if data.Geometry != nil {
		loader = bytes.Join([][]byte{webLoader, webGeometryDecoder}, []byte("\n"))
	}
	for name, data := range map[string][]byte{"index.html": html.Bytes(), "main.js": loader, "wasm_exec.js": support} {
		if err = os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

// Only replace our outputs, leaving user hosting configuration intact.
func publishWeb(tmp, out string, parts []webPart, retireLegacy bool) error {
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	names := []string{"game.wasm.gz", "wasm_exec.js", "main.js", "index.html"}
	retire := append([]string{"game.dat.gz"}, names...)
	// A custom folder may also contain a desktop build using game.dat.
	if retireLegacy {
		retire = append(retire, "game.dat", "game.wasm")
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	numbered := regexp.MustCompile(`^game\.dat\.[0-9]{3,}\.gz$`)
	for _, entry := range entries {
		if numbered.MatchString(entry.Name()) || webTexturePart.MatchString(entry.Name()) {
			retire = append(retire, entry.Name())
		}
	}
	for _, part := range parts {
		names = append(names, part.Name)
	}
	return publishBuildFiles(tmp, out, names, retire)
}

// Replace only the listed artifacts, restoring previous files on failure.
func publishBuildFiles(tmp, out string, names, retire []string) error {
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
	// Retire legacy files and excess chunks under the same rollback.
	for _, n := range retire {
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
