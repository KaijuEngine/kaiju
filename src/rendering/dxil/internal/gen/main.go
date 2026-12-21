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
	"path/filepath"
	"strings"

	"kaijuengine.com/rendering/dxil"
)

const renderer = "../../editor/editor_embedded_content/editor_content/renderer"

func main() {
	if err := bake(); err != nil {
		log.Fatal(err)
	}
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
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	seen := make(map[[32]byte]bool)
	names := make(map[string]string)
	for _, path := range paths {
		name := filepath.Base(path)
		if strings.HasPrefix(name, "ray_") || name == "depth_cube.geom.spv" {
			continue // DXR and layered geometry are outside the D3D12 raster path.
		}
		spv, err := os.ReadFile(path)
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
			vertex, err := os.ReadFile(filepath.Join(renderer, "spv", vs))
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
