// Copyright (c) 2015-present Brent Farris. MIT License.
package content_database

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/lighting"
)

// Authoring owns material and geometry extraction and depends on this package.
// The editor registers its snapshot validator at startup, so packaging uses
// the same semantics as the interactive baker, including instance overrides.
var CheckGISnapshot func(*pfs.FileSystem, string, string, []byte, lighting.Config) error

func WriteGIBake(root *pfs.FileSystem, b *lighting.GIBake) error {
	if err := b.Validate(); err != nil {
		return err
	}
	if b.Field == nil {
		return errors.New("no GI probe field to save")
	}
	raw, err := b.Field.MarshalBinary()
	if err != nil {
		return err
	}
	if _, err = b.Decode(raw); err != nil {
		return err
	}
	return atomicWrite(root, b.Path(), raw)
}

// PackageGI accepts the exact Stage bytes that will be serialized. Never
// publish a preview or quietly substitute a stale bake in a release build.
func PackageGI(root *pfs.FileSystem, stage, platform string, raw []byte, cfg lighting.Config) ([]byte, error) {
	if !cfg.Resolve(stage, platform).BakedGI.Enabled {
		return nil, nil
	}
	if platform == "js" {
		return nil, fmt.Errorf("baked GI for Stage %q on Web: the WebGPU renderer cannot sample probes. Disable baked GI for this build", stage)
	}
	b := cfg.GIFor(stage, platform)
	check := func() ([]byte, error) {
		if err := b.Validate(); err != nil {
			return nil, err
		}
		if CheckGISnapshot == nil {
			return nil, errors.New("GI authoring validation unavailable")
		}
		profilePlatform := platform
		if !lighting.ValidPlatform(platform) {
			_, profilePlatform = cfg.Scope(stage, platform)
		}
		if err := CheckGISnapshot(root, stage, profilePlatform, raw, cfg); err != nil {
			return nil, err
		}
		data, err := root.ReadFile(b.Path())
		if err != nil {
			return nil, err
		}
		_, err = b.Decode(data)
		return data, err
	}
	data, err := check()
	if err != nil {
		return nil, fmt.Errorf("baked GI for Stage %q on %s: %w. Run a production bake and save Lighting", stage, platform, err)
	}
	return data, nil
}

// A development game can continue with live lights. Publish only complete
// manifests for its platform, leaving the original project settings intact.
func (c *Cache) debugGI(root *pfs.FileSystem, cfg lighting.Config, paths map[string]string) lighting.Config {
	src := cfg
	cfg.GIBakes = nil
	for _, cc := range c.List() {
		if cc.Missing || cc.Config.Type != "Stage" || !src.Resolve(cc.Id(), runtime.GOOS).BakedGI.Enabled {
			continue
		}
		stage := cc.Id()
		raw, err := root.ReadFile(cc.Path)
		if err == nil {
			_, err = PackageGI(root, stage, runtime.GOOS, raw, src)
		}
		if err != nil {
			slog.Warn("Development build uses live lighting", "stage", stage, "reason", err)
			continue
		}
		b := src.GIFor(stage, runtime.GOOS)
		if cfg.GIBakes == nil {
			cfg.GIBakes = map[string]*lighting.GIBake{}
		}
		cfg.GIBakes[strings.Join([]string{stage, runtime.GOOS}, "@")] = b
		paths[b.AssetKey()] = b.Path()
	}
	return cfg
}
