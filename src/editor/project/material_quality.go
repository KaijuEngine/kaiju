// Copyright (c) 2015-present Brent Farris. MIT License.
package project

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring/materialcook"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

// Resolve the chosen program once, before chasing its references. Stage
// serialization must use the exact same reflection that the game will load.
type archiveMaterials struct {
	web        bool
	reader     content_archive.FileReader
	programs   map[string][]byte
	camera     map[string]bool
	embedded   map[string][]byte
	references map[string][]string
	streaming  map[string]materials.VirtualTexture
}

func (a *archiveMaterials) Read(key string) ([]byte, error) {
	if raw := a.programs[key]; len(raw) > 0 {
		return raw, nil
	}
	if a.reader == nil {
		return nil, fmt.Errorf("missing reader for %q", key)
	}
	return a.reader.Read(key)
}

func (p *Project) materialForArchive(a *archiveMaterials, cc db.CachedContent, raw []byte) ([]byte, error) {
	var src struct {
		rendering.MaterialData
		Studio *ms.State
	}
	if err := json.Unmarshal(raw, &src); err != nil {
		return nil, err
	}
	if src.Camera != nil {
		if err := rendering.ValidateCameraProgram(src.Camera); err != nil {
			return nil, err
		}
		cooked, err := json.Marshal(struct{ Camera *lighting.CameraProgram }{src.Camera})
		if err != nil {
			return nil, err
		}
		if a.camera == nil {
			a.camera = map[string]bool{}
		}
		if a.references == nil {
			a.references = map[string][]string{}
		}
		a.camera[cc.Id()] = true
		a.references[cc.Id()] = nil
		a.programs[cc.Id()] = cooked
		return cooked, nil
	}
	if src.Studio == nil || src.Program == nil {
		return raw, nil
	}
	// WebGPU reads ordinary textures except for UDIM sets. Those retain the
	// marker sampler so a Stage override can bypass the grid UV transform.
	if a.streaming == nil {
		streaming, err := p.cacheDatabase.VirtualTextures(&p.fileSystem)
		if err != nil {
			return nil, err
		}
		if a.web {
			for id, product := range streaming {
				if !product.NeedsGrid() {
					delete(streaming, id)
				}
			}
		}
		a.streaming = streaming
	}
	if err := materialcook.RefreshVirtual(context.Background(), &src.MaterialData, *src.Studio, a.streaming); err != nil {
		return nil, fmt.Errorf("%s: %w", cc.Path, err)
	}
	profile := p.Settings.MaterialQuality
	if src.Studio.Quality != nil && profile != "" {
		if approval, ok := src.Studio.Quality.Approved[profile]; ok {
			if approval.Source != ms.QualityRevision(*src.Studio) {
				return nil, fmt.Errorf("%s source changed, regenerate and approve %s again", cc.Path, profile)
			}
			alt, err := p.cacheDatabase.Read(approval.Asset)
			if err != nil || alt.Missing || alt.Config.Type != "Material" || alt.Id() == cc.Id() {
				return nil, fmt.Errorf("%s missing approved %s material %s", cc.Path, profile, approval.Asset)
			}
			data, err := p.fileSystem.ReadFile(alt.ContentPath())
			if err != nil {
				return nil, err
			}
			if ms.Digest(data) != approval.Digest {
				return nil, fmt.Errorf("%s changed, review the %s candidate again", alt.Path, profile)
			}
			candidate, err := ms.ReadSource(data)
			if err != nil {
				return nil, err
			}
			if ms.Revision(candidate) != approval.Candidate {
				return nil, fmt.Errorf("stale approval for %s", alt.Path)
			}
			if err = ms.CheckQuality(*src.Studio, candidate, nil); err != nil {
				return nil, fmt.Errorf("%s: %w", alt.Path, err)
			}
			var target rendering.MaterialData
			if err = json.Unmarshal(data, &target); err != nil {
				return nil, err
			}
			// Check approvals against the original bytes before recooking.
			if err = materialcook.RefreshVirtual(context.Background(), &target, candidate, a.streaming); err != nil {
				return nil, fmt.Errorf("%s: %w", alt.Path, err)
			}
			if err = target.ValidateProgram(); err != nil {
				return nil, err
			}
			prev, next := src.Program.Surface.Shader, target.Program.Surface.Shader
			// Activity reflects driver optimization of an individual program.
			// Inactive fields still reserve the same CPU slot for stage overrides.
			compatible := slices.EqualFunc(prev.Properties, next.Properties, func(a, b rendering.ShaderProperty) bool {
				a.Active, b.Active = false, false
				return reflect.DeepEqual(a, b)
			})
			if !compatible || !reflect.DeepEqual(prev.Responses, next.Responses) || !reflect.DeepEqual(prev.InstanceLayout, next.InstanceLayout) {
				return nil, fmt.Errorf("%s: incompatible cooked parameter or gameplay layout", alt.Path)
			}
			// The archived material and internal shader cache identity belong
			// to the master even when the candidate is separately exported.
			for _, module := range []*rendering.MaterialModule{&target.Program.Surface, target.Program.VirtualFeedback, target.Program.Shadow, target.Program.Motion} {
				if module == nil {
					continue
				}
				shader := &module.Shader
				shader.Name = prev.Name + strings.TrimPrefix(shader.Name, next.Name)
				shader.VertexSpv = shader.Name + ".vert.spv"
				shader.FragmentSpv = shader.Name + ".frag.spv"
			}
			src.MaterialData = target
			src.Studio = &candidate
		}
	}
	if src.Studio.Quality != nil {
		for id, digest := range src.Studio.Quality.Dependencies {
			if !db.MatchesBakeDependency(p.FileSystem(), p.CacheDatabase(), id, digest) {
				return nil, fmt.Errorf("%s bake dependency %s missing or changed, rebake before export", cc.Path, id)
			}
		}
	}
	if src.RenderPass == "studio-probe.renderpass" {
		return nil, fmt.Errorf("%s contains a diagnostic shader", cc.Path)
	}
	src.Program.Picking = nil
	if err := src.ValidateProgram(); err != nil {
		return nil, err
	}
	if a.web {
		program, err := materials.Compile(src.Studio.Doc)
		if err != nil {
			return nil, fmt.Errorf("compile WebGPU material %s: %w", cc.Path, err)
		}
		opts := materials.MeshWGSL{Skinned: src.Studio.Skinned, PBR: src.Studio.PBR, TwoSided: src.Studio.TwoSided,
			Blend: src.Studio.Blend, AlphaCutoff: src.Studio.Cutoff}
		if err := rendering.CookWebMaterial(src.Program, program, opts); err != nil {
			return nil, fmt.Errorf("cook WebGPU material %s: %w", cc.Path, err)
		}
	}
	// A private painted mask is a valid in-memory texture. Deduplicate it in
	// the archive instead of making the game parse base64 for every draw.
	for i, t := range src.Textures {
		if textures.IsEmbeddedBaked(t.Texture) {
			data, err := textures.EmbeddedBaked(t.Texture)
			if err != nil {
				return nil, err
			}
			if _, err := textures.ReadBaked(data); err != nil {
				return nil, err
			}
			key := "#baked/" + ms.Digest(data)
			a.embedded[key] = data
			src.Textures[i].Texture = textures.BakedData + key
		}
	}
	if a.references == nil {
		a.references = map[string][]string{}
	}
	a.references[cc.Id()] = []string{src.ShaderPipeline, src.RenderPass, src.PrepassMaterial}
	if src.Program.Motion != nil {
		a.references[cc.Id()] = append(a.references[cc.Id()], "rigid_motion.renderpass", "rigid_motion.shaderpipeline")
	}
	for _, v := range src.ViewModeOverrides {
		a.references[cc.Id()] = append(a.references[cc.Id()], v)
	}
	for _, slot := range src.Textures {
		a.references[cc.Id()] = append(a.references[cc.Id()], ms.TextureID(slot.Texture))
	}
	data, err := json.Marshal(src.MaterialData)
	if err == nil {
		a.programs[cc.Id()] = data
		a.programs[cc.Path] = data
		a.programs[strings.TrimPrefix(cc.Path, "Content/")] = data
	}
	return data, err
}
