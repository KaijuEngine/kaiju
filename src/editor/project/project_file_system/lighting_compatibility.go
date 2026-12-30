// Copyright (c) 2015-present Brent Farris. MIT License.
package project_file_system

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"kaijuengine.com/rendering"
)

// SupportsLocalLighting checks a resolved SDK without executing project code.
func SupportsLocalLighting(root fs.FS) (bool, error) {
	raw, err := fs.ReadFile(root, "rendering/material_program.go")
	want := fmt.Sprintf("const MaterialLightingVersion = %d", rendering.MaterialLightingVersion)
	for line := range bytes.Lines(raw) {
		if string(bytes.TrimSpace(line)) == want {
			return true, nil
		}
	}
	return false, err
}

// CheckLightingRuntime checks the selected runtime before publishing shaders
// with the local light buffer and atlas bindings. The previous SDK accepted
// the same lighting JSON but could not load those descriptors.
func (fs *FileSystem) CheckLightingRuntime() error {
	cfg, err := fs.EngineConfig()
	if err != nil {
		return err
	}
	root := fs.FullPath(KaijuSrcFolder)
	if cfg.Mode != "embedded" {
		root, err = fs.EngineRoot()
		if err != nil {
			return err
		}
	}
	supported, err := SupportsLocalLighting(os.DirFS(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil // No Studio implementation to identify in this workspace.
	}
	if err != nil || supported {
		return err
	}
	if cfg.Mode == "managed" {
		return fmt.Errorf("managed SDK %s cannot load the current lighting shaders. Upgrade with \"-upgradeproject=%s\" or use the matching editor", cfg.Version, fs.Name())
	}
	return fmt.Errorf("%s engine cannot load the current lighting shaders. Update its sources or select a compatible SDK before refreshing stock content", cfg.Mode)
}

// CheckLightingCompatibility also catches switching to a current SDK without
// refreshing the project's stock shaders. Both debug and archive games read
// those files from database/stock, while Stage uses the editor's copies.
func (fs *FileSystem) CheckLightingCompatibility() error {
	if err := fs.CheckLightingRuntime(); err != nil {
		return err
	}
	if path, err := fs.OutdatedLightingShader(); err != nil {
		return err
	} else if path != "" {
		return fmt.Errorf("%s predates the current lighting shaders. Refresh stock content with \"-upgradeproject=%s\" using the matching editor", path, fs.Name())
	}
	return nil
}

func (fs *FileSystem) OutdatedLightingShader() (string, error) {
	for _, name := range []string{"light_depth.shader", "pbr.shader", "pbr_opaque.shader", "pbr_masked.shader", "pbr_skinned.shader", "pbr_transparent.shader"} {
		path := StockFolder + "/" + name
		raw, err := fs.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		// Optimized SPIR-V strips names. Check the reflected set and binding.
		var shader struct {
			LayoutGroups []struct {
				Type    string
				Layouts []struct{ Set, Binding int }
			}
		}
		if err := json.Unmarshal(raw, &shader); err != nil {
			return path, nil // A refresh can also repair truncated stock.
		}
		var buffer, atlas, vertexProbes, fragmentProbes bool
		for _, group := range shader.LayoutGroups {
			for _, layout := range group.Layouts {
				if layout.Set == 0 {
					buffer = buffer || layout.Binding == 12
					atlas = atlas || layout.Binding == 13
					if layout.Binding == 14 {
						vertexProbes = vertexProbes || group.Type == "Vertex"
						fragmentProbes = fragmentProbes || group.Type == "Fragment"
					}
				}
			}
		}
		if !buffer || (name != "light_depth.shader" && (!atlas || !vertexProbes || !fragmentProbes)) {
			return path, nil
		}
	}
	return "", nil
}
