package project

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/internal/gobuild"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

const discoveryPath = pfs.EditorCache + "/debug-components.cache"

func (p *Project) cachedBindings(key []byte) ([]codegen.GeneratedType, bool) {
	if key == nil {
		return nil, false
	}
	raw, err := p.fileSystem.ReadFile(discoveryPath)
	if err != nil || len(raw) <= sha256.Size {
		return nil, false
	}
	payload := raw[sha256.Size:]
	sum := sha256.Sum256(append(key, payload...))
	if !bytes.Equal(sum[:], raw[:sha256.Size]) {
		return nil, false
	}
	data, err := codegen.UnmarshalDiscovery(payload)
	return data, err == nil
}

// The inspector may reuse discovery. Build and export must always type check
// the actual target packages, independent of this machine-local snapshot.
func (p *Project) inspectorBindings() ([]codegen.GeneratedType, error) {
	return p.inspectorBindingsContext(context.Background())
}

// DiscoverInspector builds a detached catalog. Only the editor thread can
// publish it, after checking that this is still the active stage load.
func (p *Project) DiscoverInspector(ctx context.Context) ([]codegen.GeneratedType, error) {
	p.readCodeMu.Lock()
	defer p.readCodeMu.Unlock()
	p.buildMu.Lock()
	defer p.buildMu.Unlock()
	return p.inspectorBindingsContext(ctx)
}

func (p *Project) PublishInspector(data []codegen.GeneratedType) {
	p.OnEntityDataUpdated.Execute(p.replaceBindings(data))
}

func (p *Project) inspectorBindingsContext(ctx context.Context) ([]codegen.GeneratedType, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := p.discoveryKey()
	if data, ok := p.cachedBindings(key); ok {
		slog.Debug("using cached component discovery", "count", len(data))
		return data, nil
	}
	data, err := codegen.DiscoverContext(ctx, p.fileSystem.Name(), componentPackages, []string{"debug"}, p.buildEnvironment(gobuild.Environment()))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// Do not cache a partial catalog, or a scan that overlapped an edit.
	if err == nil && key != nil {
		if !bytes.Equal(key, p.discoveryKey()) {
			return nil, errors.New("component sources changed during discovery")
		}
		if payload, err := codegen.MarshalDiscovery(data); err == nil {
			sum := sha256.Sum256(append(key, payload...))
			// Readers reject partial writes via the checksum above.
			if err := p.fileSystem.WriteFile(discoveryPath, append(sum[:], payload...), 0600); err != nil {
				slog.Debug("writing component discovery cache", "error", err)
			}
		}
	}
	return data, err
}

// For a managed SDK, Open has already verified the full source tree against
// its SHA-256 pin. Fall back to discovery when other editable modules,
// overlays or native sources could affect the result outside the game tree.
func (p *Project) discoveryKey() []byte {
	root := &p.fileSystem
	cfg, err := p.EngineConfig()
	if err != nil || cfg.Mode != "managed" || os.Getenv("CGO_ENABLED") == "1" || root.Exists("vendor") {
		return nil
	}
	sdk, ok := root.ActiveEngineRoot(cfg)
	if !ok {
		return nil
	}
	h := sha256.New()
	// Bump when discovery or the serialized layout changes.
	fmt.Fprintln(h, "debug-components-v2", gobuild.WithPrecision(nil), runtime.Version(), runtime.GOOS, runtime.GOARCH, cfg.Version)
	if !hashDiscoveryEnvironment(h) || !hashDiscoveryWorkspace(h, root, sdk) {
		return nil
	}
	return h.Sum(nil)
}

func hashDiscoveryEnvironment(h io.Writer) bool {
	driver := os.Getenv("GOPACKAGESDRIVER")
	if driver == "" {
		if _, err := exec.LookPath("gopackagesdriver"); err == nil {
			return false
		}
	} else if driver != "off" {
		return false
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		return false
	}
	tool, err := os.Stat(goTool)
	if err != nil {
		return false
	}
	fmt.Fprintln(h, goTool, tool.Size(), tool.ModTime().UnixNano())
	for _, name := range []string{"GOOS", "GOARCH", "GOEXPERIMENT", "GOTOOLCHAIN", "GOROOT", "GOPATH", "GOMODCACHE", "GOFLAGS",
		"GOAMD64", "GOARM64", "GOARM", "GO386", "GOPPC64", "GOMIPS", "GOMIPS64", "GORISCV64", "GOWASM", "GOPACKAGESDRIVER"} {
		fmt.Fprintf(h, "%s=%q\n", name, os.Getenv(name))
	}
	goenv := os.Getenv("GOENV")
	if goenv == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return false
		}
		goenv = filepath.Join(config, "go", "env")
	}
	flags := os.Getenv("GOFLAGS")
	if goenv != "off" {
		if raw, err := os.ReadFile(goenv); err == nil {
			fmt.Fprintf(h, "%q\n", raw)
			flags += string(raw)
		} else if !os.IsNotExist(err) {
			return false
		}
	}
	return !strings.Contains(flags, "-overlay") && !strings.Contains(flags, "-modfile")
}

func hashDiscoveryWorkspace(h io.Writer, root *pfs.FileSystem, sdk string) bool {
	work, err := root.ReadFile(pfs.ProjectWorkFile)
	if err != nil {
		return false
	}
	w, err := modfile.ParseWork(pfs.ProjectWorkFile, work, nil)
	if err != nil || len(w.Use) != 2 || len(w.Replace) > 0 {
		return false
	}
	base, err := filepath.Abs(root.Name())
	if err != nil {
		return false
	}
	var modules []string
	for _, use := range w.Use {
		path := use.Path
		if !filepath.IsAbs(path) {
			path = filepath.Join(base, path)
		}
		modules = append(modules, filepath.Clean(path))
	}
	if !slices.Contains(modules, sdk) || !slices.Contains(modules, filepath.Join(base, pfs.ProjectCodeFolder)) {
		return false
	}
	sdkMod, err := os.ReadFile(filepath.Join(sdk, "go.mod"))
	if err != nil {
		return false
	}
	if m, err := modfile.Parse("go.mod", sdkMod, nil); err != nil || len(m.Replace) > 0 {
		return false
	}
	fmt.Fprintf(h, "%q\n", work)
	if sums, err := root.ReadFile(pfs.ProjectWorkFile + ".sum"); err == nil {
		fmt.Fprintf(h, "%q\n", sums)
	} else if !os.IsNotExist(err) {
		return false
	}
	return hashDiscoverySources(h, root) == nil
}

func hashDiscoverySources(h io.Writer, root *pfs.FileSystem) error {
	// Hash contents, not timestamps. This also covers Lua declarations,
	// build constraints, package additions/removals and embedded files.
	return fs.WalkDir(root.FS(), pfs.ProjectCodeFolder, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "vendor" {
				return fs.ErrInvalid
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		// A go:embed pattern can start or stop matching even if no Go
		// source changed. Only the name of a binary asset affects discovery.
		if !strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, ".component.lua") &&
			d.Name() != "go.mod" && d.Name() != "go.sum" {
			fmt.Fprintf(h, "%q:0:", path)
			return nil
		}
		b, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		if path == pfs.ProjectModFile {
			m, err := modfile.Parse(path, b, nil)
			if err != nil || len(m.Replace) > 0 {
				return fs.ErrInvalid
			}
		}
		// Discover overlays this generated file with an empty package.
		if path == pfs.EntityDataBindingInit && bytes.HasPrefix(b, []byte("// Code generated by Kaiju")) {
			return nil
		}
		fmt.Fprintf(h, "%q:%d:", path, len(b))
		h.Write(b)
		return nil
	})
}
