// Copyright (c) 2015-present Brent Farris. MIT License.

// Run via go generate ./rendering/dxil from src. Use the checked-in
// compiled shaders as inputs, including their original optimization flags.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"kaijuengine.com/rendering/dxil"
)

const renderer = "../../editor/editor_embedded_content/editor_content/renderer"

func main() {
	if err := bake(); err != nil {
		log.Fatal(err)
	}
}

// Compile D3D12-only specializations in memory. The standard SPIR-V and
// reflection remain the shared Vulkan and D3D12 material contract.
func particleVariants() (map[string][]byte, error) {
	variants := make(map[string][]byte)
	compile := func(name, source, define string) error {
		cmd := exec.Command("glslc", "--target-env=vulkan1.1", "-O", "-D"+define, source, "-o", "-")
		cmd.Dir = filepath.Join(renderer, "src")
		var diag bytes.Buffer
		cmd.Stderr = &diag
		spv, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("glslc %s: %w: %s", source, err, diag.String())
		}
		variants[name] = spv
		return nil
	}
	for shape := range 4 {
		for _, stage := range []string{"vert", "frag"} {
			name := fmt.Sprintf("vfx_billboard_%d.%s.spv", shape, stage)
			if err := compile(name, "vfx."+stage, fmt.Sprintf("VFX_BILLBOARD=%d", shape)); err != nil {
				return nil, err
			}
		}
	}
	if err := compile("vfx_event_cull.comp.spv", "vfx_event.comp", "VFX_SAMPLE_CULL"); err != nil {
		return nil, err
	}
	if err := compile("dxr_skin.comp.spv", "ray_skin.comp", "KAIJU_DXR"); err != nil {
		return nil, err
	}
	return variants, nil
}

func bake() error {
	owners := make(map[string]string)
	shaders, err := filepath.Glob(renderer + "/shaders/*.shader")
	if err != nil || len(shaders) == 0 {
		return fmt.Errorf("cannot enumerate shader definitions under %s", renderer)
	}
	for _, path := range shaders {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var def struct{ VertexSpv, FragmentSpv, GeometrySpv string }
		if err := json.Unmarshal(raw, &def); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if def.GeometrySpv == "" && def.VertexSpv != "" && def.FragmentSpv != "" {
			// Rigid and skinned variants share a fragment and output layout.
			owners[def.FragmentSpv] = def.VertexSpv
		}
	}
	paths, err := filepath.Glob(renderer + "/spv/*.spv")
	if err != nil || len(paths) == 0 {
		return fmt.Errorf("cannot enumerate SPIR-V under %s", renderer)
	}
	variants, err := particleVariants()
	if err != nil {
		return err
	}
	var extra []string
	for name := range variants {
		extra = append(extra, name)
		if strings.HasSuffix(name, ".frag.spv") {
			owners[name] = strings.TrimSuffix(name, ".frag.spv") + ".vert.spv"
		}
	}
	slices.Sort(extra)
	paths = append(paths, extra...)
	read := func(name string) ([]byte, error) {
		if spv := variants[name]; spv != nil {
			return spv, nil
		}
		return os.ReadFile(filepath.Join(renderer, "spv", name))
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	seen := make(map[[32]byte]bool)
	names := make(map[string]string)
	for _, path := range paths {
		name := filepath.Base(path)
		if strings.HasPrefix(name, "ray_pbr") {
			owners[name] = "pbr.vert.spv"
		} else if strings.HasPrefix(name, "ray_") || name == "depth_cube.geom.spv" {
			continue // Dedicated DXR passes are compiled separately below.
		}
		spv, err := read(name)
		if err != nil {
			return err
		}
		id := sha256.Sum256(spv)
		names[name] = fmt.Sprintf("%x", id)
		if seen[id] {
			continue
		}
		seen[id] = true
		var code []byte
		if vs := owners[name]; vs != "" {
			vertex, err := read(vs)
			if err != nil {
				return err
			}
			code, err = dxil.CompileFragment(spv, vertex)
			if err != nil {
				return fmt.Errorf("%s + %s: %w", vs, name, err)
			}
		} else {
			stage := map[string]string{".vert": "Vertex", ".frag": "Fragment", ".comp": "Compute"}[filepath.Ext(strings.TrimSuffix(name, ".spv"))]
			code, err = dxil.Compile(spv, stage)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		entry, err := w.Create(names[name])
		if err != nil {
			return err
		}
		if _, err := entry.Write(code); err != nil {
			return err
		}
	}
	rays, err := dxrShaders()
	if err != nil {
		return err
	}
	for _, name := range []string{"dxr_effects", "dxr_indirect", "dxr_resolve", "dxr_library"} {
		code := rays[name]
		id := sha256.Sum256(code)
		names[name] = fmt.Sprintf("%x", id)
		entry, err := w.Create(names[name])
		if err != nil {
			return err
		}
		if _, err := entry.Write(code); err != nil {
			return err
		}
		seen[id] = true
	}
	index, err := w.Create("index.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(index).Encode(names); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	fmt.Printf("Compiled %d unique stock modules (%d bytes)\n", len(seen), buf.Len())
	return os.WriteFile("stock.dxilpack", buf.Bytes(), 0644)
}
