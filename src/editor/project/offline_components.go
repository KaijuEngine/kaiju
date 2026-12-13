package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/mod/modfile"
	"kaijuengine.com/editor/codegen"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// DiscoverComponentBindings inspects the saved debug sources without opening
// the editor project, generating imports or executing package initializers.
func DiscoverComponentBindings(ctx context.Context, fs *pfs.FileSystem) ([]codegen.GeneratedType, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := filepath.Abs(fs.Name())
	if err != nil {
		return nil, err
	}
	var data []byte
	if fs.Exists(pfs.EngineConfigFile) {
		engine, err := fs.EngineRoot()
		if err != nil {
			return nil, err
		}
		data, err = fs.Workspace(engine)
		if err != nil {
			return nil, err
		}
	} else {
		data, err = fs.ReadFile(pfs.ProjectWorkFile)
	}
	if err != nil {
		return nil, err
	}
	work, err := modfile.ParseWork(pfs.ProjectWorkFile, data, nil)
	if err != nil {
		return nil, err
	}
	// Even a read-only go list can update go.work.sum. Redirect both files
	// together and preserve the original base for relative module paths.
	absolute := func(line *modfile.Line, path string) {
		if !filepath.IsAbs(path) {
			line.Token[len(line.Token)-1] = modfile.AutoQuote(filepath.Join(root, path))
		}
	}
	for _, use := range work.Use {
		absolute(use.Syntax, use.Path)
	}
	for _, repl := range work.Replace {
		if repl.New.Version == "" {
			absolute(repl.Syntax, repl.New.Path)
		}
	}
	dir, err := os.MkdirTemp("", "kaiju-inspect-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, pfs.ProjectWorkFile)
	if err := os.WriteFile(file, modfile.Format(work.Syntax), 0600); err != nil {
		return nil, err
	}
	if sums, err := fs.ReadFile(pfs.ProjectWorkFile + ".sum"); err == nil {
		if err := os.WriteFile(file+".sum", sums, 0600); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	// Inspection uses only the local Go toolchain and cached dependencies.
	// The checksum database can otherwise make requests even with GOPROXY off.
	env := append(os.Environ(), "GOWORK="+file, "GOTOOLCHAIN=local", "CGO_ENABLED=0",
		"GOPACKAGESDRIVER=off", "GOPROXY=off", "GONOPROXY=none", "GOSUMDB=off", "GOFLAGS=-mod=readonly")
	return codegen.DiscoverContext(ctx, root, componentPackages, []string{"debug"}, env)
}
