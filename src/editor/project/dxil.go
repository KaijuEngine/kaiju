// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/dxil"
)

// Keep the saved Windows preference intact when opening a project on
// another platform. Only Windows x64 games can use the D3D12 backend.
func (s *Settings) useD3D12() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && s.Renderer == rendering.BackendD3D12
}

// Preserve the environment overrides for one-off builds and Play launches.
func forceD3D12() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" &&
		(os.Getenv("KAIJU_BUILD_D3D12") == "1" || os.Getenv("KAIJU_RENDERER") == rendering.BackendD3D12)
}

func (p *Project) buildDXIL() bool {
	return p.Settings.useD3D12() || forceD3D12()
}

func ConfigureGameRenderer(cmd *exec.Cmd) {
	if forceD3D12() {
		cmd.Env = append(cmd.Environ(), "KAIJU_RENDERER="+rendering.BackendD3D12)
	}
}

type dxilProducts map[string][]byte

func (out dxilProducts) add(stage string, code, vertex []byte) error {
	if len(code) == 0 {
		return fmt.Errorf("%s shader has no SPIR-V", stage)
	}
	if len(dxil.Lookup(code)) > 0 && (len(vertex) == 0 || len(dxil.Lookup(vertex)) > 0) {
		return nil
	}
	key := rendering.DXILAssetKey(code, vertex)
	if _, ok := out[key]; ok {
		return nil
	}
	var native []byte
	var err error
	if stage == "Fragment" {
		native, err = dxil.CompileFragment(code, vertex)
	} else {
		native, err = dxil.Compile(code, stage)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", stage, err)
	}
	out[key] = native
	return nil
}

func (out dxilProducts) graphics(vertex, fragment []byte) error {
	if err := out.add("Vertex", vertex, nil); err != nil {
		return err
	}
	if fragment != nil {
		return out.add("Fragment", fragment, vertex)
	}
	return nil
}

func (out dxilProducts) material(raw []byte) error {
	var m rendering.MaterialData
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	if m.Camera != nil {
		return out.add("Compute", m.Camera.Code, nil)
	}
	if p := m.Program; p != nil {
		for _, mod := range []*rendering.MaterialModule{&p.Surface, p.Shadow, p.Motion, p.Picking} {
			if mod != nil {
				if err := out.graphics(mod.Vertex, mod.Fragment); err != nil {
					return fmt.Errorf("%s: %w", mod.Shader.Name, err)
				}
			}
		}
	}
	return nil
}

func (p *Project) readSPV(key string) ([]byte, error) {
	if cc, err := p.cacheDatabase.Resolve(key); err == nil {
		if cc.Missing || cc.Config.Type != "Spv" {
			return nil, fmt.Errorf("missing SPIR-V asset %q", key)
		}
		return p.fileSystem.ReadFile(cc.ContentPath())
	}
	if filepath.IsLocal(key) && key == filepath.Base(key) {
		return p.fileSystem.ReadFile(filepath.Join(pfs.StockFolder, key))
	}
	return nil, fmt.Errorf("unknown SPIR-V asset %q", key)
}

func (out dxilProducts) shader(p *Project, raw []byte) error {
	var s rendering.ShaderData
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if s.GeometrySpv != "" || s.TessellationControlSpv != "" || s.TessellationEvaluationSpv != "" {
		return fmt.Errorf("D3D12 does not support geometry or tessellation stages")
	}
	if s.ComputeSpv != "" {
		code, err := p.readSPV(s.ComputeSpv)
		if err != nil {
			return err
		}
		return out.add("Compute", code, nil)
	}
	vertex, err := p.readSPV(s.VertexSpv)
	if err != nil {
		return err
	}
	var fragment []byte
	if s.FragmentSpv != "" {
		fragment, err = p.readSPV(s.FragmentSpv)
		if err != nil {
			return err
		}
	}
	return out.graphics(vertex, fragment)
}

// Release uses exactly the reachable, quality-selected materials. Debug
// games resolve the original products and can load any Stage by ID.
func (p *Project) cookDXIL(content []db.CachedContent, programs map[string][]byte) (dxilProducts, error) {
	out := dxilProducts{}
	streaming, err := p.cacheDatabase.VirtualTextures(&p.fileSystem)
	if err != nil {
		return nil, err
	}
	for _, cc := range content {
		if cc.Missing || (cc.Config.Type != "Material" && cc.Config.Type != "Shader") {
			continue
		}
		raw := programs[cc.Id()]
		var err error
		if raw == nil {
			path := cc.ContentPath()
			if cc.Config.Type == "Material" {
				path, err = db.DebugMaterialPath(&p.fileSystem, cc, streaming)
				if err != nil {
					return nil, err
				}
			}
			raw, err = p.fileSystem.ReadFile(path)
			if err != nil {
				return nil, err
			}
		}
		if cc.Config.Type == "Shader" {
			err = out.shader(p, raw)
		} else {
			err = out.material(raw)
		}
		if err != nil {
			return nil, fmt.Errorf("cook D3D12 %s: %w", cc.Path, err)
		}
	}
	return out, nil
}
