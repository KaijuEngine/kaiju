package editor

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"golang.org/x/mod/module"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/editor/internal/updater"
)

const buildUpdateArg = "kaiju-update-build"

type pluginSnapshot struct {
	Plugins  []editor_plugin.PluginInfo
	Modules  []string
	Versions map[string]string
	Sources  string
}

func localFingerprint(plugins []editor_plugin.PluginInfo) (string, error) {
	h := sha256.New()
	local := false
	for _, p := range plugins {
		if !p.Config.Enabled || strings.HasPrefix(p.Path, "git://") {
			continue
		}
		local = true
		fmt.Fprintf(h, "%q\n", p.Config.PackageName)
		err := filepath.WalkDir(p.Path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Name() == "plugin.json" || d.Name() == "go.work" || d.Name() == "go.work.sum" {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("unsupported plugin file %s", path)
			}
			digest, err := updater.Digest(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%q %s\n", strings.TrimPrefix(path, p.Path), digest)
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	if !local {
		return "", nil
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func pluginBuildFlags(plugins []editor_plugin.PluginInfo) (string, error) {
	if !updater.Enabled() {
		return "", nil
	}
	hash, err := localFingerprint(plugins)
	if err != nil {
		return "", err
	}
	const prefix = " -X kaijuengine.com/editor/internal/updater."
	return prefix + "Tag=" + updater.Tag + prefix + "Revision=" + updater.Revision + prefix + "PublicKeys=" + updater.PublicKeys + prefix + "LocalSources=" + hash, nil
}

func moduleVersion(info *debug.BuildInfo, path string) string {
	for _, dep := range info.Deps {
		if dep.Path == path && dep.Replace == nil && module.Check(path, dep.Version) == nil {
			return dep.Version
		}
	}
	return ""
}

func installedPlugins() (pluginSnapshot, error) {
	var s pluginSnapshot
	plugins, err := editor_plugin.EnabledForUpdate()
	if err != nil {
		return s, err
	}
	s.Plugins = plugins
	s.Sources, err = localFingerprint(plugins)
	if err != nil {
		return s, err
	}
	if s.Sources != updater.LocalSources {
		return s, errors.New("local plugin sources changed or are unknown. Recompile in Settings before updating")
	}
	info, ok := debug.ReadBuildInfo()
	s.Versions = map[string]string{}
	for n, p := range plugins {
		path, err := modulePathFromInfo(p)
		if err != nil {
			return s, err
		}
		s.Modules = append(s.Modules, path)
		if strings.HasPrefix(p.Path, "git://") {
			if !ok || moduleVersion(info, path) == "" {
				return s, fmt.Errorf("cannot determine installed version of %s", path)
			}
			v := moduleVersion(info, path)
			s.Versions[path] = v
			plugins[n].Path = "git://" + path + "@" + v
		}
	}
	slices.Sort(s.Modules)
	if !slices.Equal(s.Modules, slices.Sorted(maps.Keys(editorPluginRegistry))) {
		return s, errors.New("enabled plugins differ from this editor. Recompile in Settings first")
	}
	return s, nil
}

// This private command runs in the verified stock nightly. It always builds
// inside a fresh folder and never installs the result or writes plugin.json.
func buildUpdate() error {
	if !updater.Enabled() {
		return errors.New("not a packaged nightly")
	}
	var s pluginSnapshot
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&s); err != nil {
		return err
	}
	ps, err := editor_plugin.EnabledForUpdate()
	if err != nil {
		return err
	}
	for n, p := range ps {
		if strings.HasPrefix(p.Path, "git://") {
			path, err := modulePathFromInfo(p)
			if err != nil {
				return err
			}
			v := s.Versions[path]
			if err = module.Check(path, v); err != nil {
				return err
			}
			ps[n].Path = "git://" + path + "@" + v
		}
	}
	if !slices.Equal(ps, s.Plugins) {
		return errors.New("plugin configuration changed")
	}
	if hash, err := localFingerprint(ps); err != nil || hash != s.Sources {
		return errors.New("local plugin sources changed before compilation")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, "compile-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err = compilePlugins(ps, filepath.Join(tmp, "src"), filepath.Join(tmp, "candidate"+updater.ExeSuffix()), false); err != nil {
		return err
	}
	if hash, err := localFingerprint(ps); err != nil || hash != s.Sources {
		return errors.New("local plugin sources changed during compilation")
	}
	dst := filepath.Join(root, "candidate"+updater.ExeSuffix())
	if _, err = os.Lstat(dst); !os.IsNotExist(err) {
		return errors.New("candidate already exists")
	}
	return os.Rename(filepath.Join(tmp, "candidate"+updater.ExeSuffix()), dst)
}

func (s pluginSnapshot) rebuild(ctx context.Context, stock, dir string) (string, error) {
	if len(s.Modules) == 0 {
		return stock, nil
	}
	input, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, stock, buildUpdateArg)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(string(input))
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("rebuild failed: %w\n%s", err, out)
	}
	path := filepath.Join(dir, "candidate"+updater.ExeSuffix())
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return "", err
	}
	for module, v := range s.Versions {
		if moduleVersion(info, module) != v {
			return "", fmt.Errorf("could not preserve %s at %s", module, v)
		}
	}
	return path, nil
}
