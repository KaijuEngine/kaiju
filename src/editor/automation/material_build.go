package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine/assets"
	m "kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// Emission and analysis only use the portable compiler. Native compilation
// (glslc + binary reflection) happens on preview and save.
func materialBuild(b *batch, name string, a Args) (any, error) {
	for key := range a {
		switch key {
		case "path", "id", "variation", "preset":
			continue
		case "profile":
			if name == "material.profile" {
				continue
			}
		case "source":
			if name == "material.validate" && len(a) == 1 {
				continue
			}
		case "backend", "stage", "pass":
			if name == "material.compile" {
				continue
			}
		}
		return nil, fmt.Errorf("unexpected %s option %q", name, key)
	}
	var s ms.State
	var savedID string
	if source, ok := a["source"]; ok {
		// A proposal may not compile yet. Inspect its diagnostics without
		// replacing the last valid draft or invoking an external compiler.
		if err := materialDecode(source, &s); err != nil {
			return nil, err
		}
	} else {
		d, err := b.resolveMaterial(a)
		if err != nil {
			return nil, err
		}
		s = d.State
		savedID = d.ID
	}
	out := Args{"revision": ms.Revision(s)}
	p, err := m.Compile(s.Doc)
	if name == "material.validate" {
		if err == nil {
			err = validateStudio(b.doc, s, p)
		}
		diagnostics := []Args{}
		if err != nil {
			issue := Args{"message": err.Error(), "path": "material"}
			var diagnostic *m.Diagnostic
			if errors.As(err, &diagnostic) {
				issue["path"], issue["stage"], issue["message"] = diagnostic.Path, string(diagnostic.Stage), diagnostic.Message
			}
			diagnostics = append(diagnostics, issue)
		}
		out["valid"], out["diagnostics"] = err == nil, diagnostics
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if name == "material.profile" && p.Domain == m.DomainCamera {
		if err := validateStudio(b.doc, s, p); err != nil {
			return nil, err
		}
		samples := 0
		for _, ins := range p.Modules[0].Instructions {
			switch ins.Op {
			case "previous_pass", "camera_depth", "history_color":
				samples++
			}
		}
		out["analysis"] = "optimized camera graph, excludes camera resolve and final mix"
		out["instructions"], out["textureSamples"] = len(p.Modules[0].Instructions), samples
		out["history"], out["variants"], out["stages"] = p.CameraHistory(), []string{"camera"}, []string{"compute"}
		return out, nil
	}
	if name == "material.profile" {
		profile, _ := a["profile"].(string)
		if profile == "" {
			profile = "Desktop"
		}
		var cooked *rendering.MaterialProgram
		if savedID != "" {
			raw, _, _, e := b.doc.StudioSource(savedID)
			var asset struct {
				rendering.MaterialData
				Studio ms.State
			}
			if e == nil && json.Unmarshal(raw, &asset) == nil && ms.Revision(asset.Studio) == ms.Revision(s) {
				cooked = asset.Program
			}
		}
		cost, err := b.doc.MaterialProfile(s, p, profile, cooked)
		if err != nil {
			return nil, err
		}
		variants := studioPasses(s, p)
		out["analysis"] = "optimized graph IR, excludes renderer lighting and driver optimizations"
		out["stages"], out["instructions"], out["textureSamples"] = cost.Stages, cost.Instructions, cost.Samples
		out["cost"], out["instanceBytes"], out["textureBytes"] = cost, cost.Instance, cost.Bytes
		out["variants"], out["uniformBytes"], out["requirements"] = variants, p.Reflection.UniformSize, p.Reflection.Requirements
		return out, nil
	}
	backend := "mesh"
	var target m.Backend
	requested := a["backend"]
	if requested == nil && p.Domain == m.DomainCamera {
		requested = "camera"
	}
	switch requested {
	case "camera":
		backend, target = "camera", m.CameraGLSL{}
	case nil, "mesh":
		pass := "surface"
		if requested, ok := a["pass"]; ok {
			pass, _ = requested.(string)
		}
		if !slices.Contains(studioPasses(s, p), pass) {
			return nil, errors.New("choose surface, picking or an enabled shadow or motion pass")
		}
		meshTarget := studioTarget(s, pass)
		virtual, err := studioSamples(b.doc, s, p)
		if err != nil {
			return nil, err
		}
		meshTarget.VirtualSamples = virtual
		target = meshTarget
		out["pass"] = pass
	case "glsl":
		backend, target = "glsl", m.GLSL{}
	case "wgsl":
		backend, target = "wgsl", m.WGSL{}
	default:
		return nil, errors.New("choose backend mesh, camera, glsl or wgsl")
	}
	if backend != "mesh" && a["pass"] != nil {
		return nil, errors.New("pass requires the mesh backend")
	}
	sources, err := p.Emit(target)
	if err != nil {
		return nil, err
	}
	stages := Args{}
	for _, source := range sources {
		if a["stage"] != nil && a["stage"] != string(source.Stage) {
			continue
		}
		lines := Args{}
		for number, origins := range source.Lines {
			lines[strconv.Itoa(number)] = origins
		}
		stages[string(source.Stage)] = Args{"code": source.Code, "lines": lines}
	}
	if len(stages) == 0 {
		return nil, errors.New("no such stage in this material")
	}
	out["backend"], out["stages"] = backend, stages
	return out, nil
}

func studioPasses(s ms.State, p m.Program) []string {
	passes := []string{"surface", "picking"}
	if s.Shadows {
		passes = append(passes, "shadow")
	}
	if ok, _, _ := p.VertexMotion(); ok && !m.IsBlended(s.Blend) {
		passes = append(passes, "motion")
	}
	return passes
}

func studioTarget(s ms.State, pass string) m.RendererGLSL {
	return m.RendererGLSL{Skinned: s.Skinned, Blend: s.Blend, TwoSided: s.TwoSided, PBR: s.PBR, AlphaCutoff: s.Cutoff, Picking: pass == "picking", Shadow: pass == "shadow", Motion: pass == "motion"}
}

func studioSamples(doc *Document, s ms.State, p m.Program) ([]m.VirtualSample, error) {
	products, err := doc.StudioVirtualTextures(s.Doc)
	if err != nil || len(products) == 0 {
		return nil, err
	}
	layout, err := p.RendererLayout()
	if err != nil {
		return nil, err
	}
	var virtual []m.VirtualSample
	for i, pair := range layout.Samplers {
		if product, ok := products[pair.Texture.Asset]; ok && (!pair.Resident || product.NeedsGrid()) {
			virtual = append(virtual, m.VirtualSample{Slot: i, Nearest: strings.EqualFold(pair.Sampler.Asset, "nearest"), UDIMCols: product.UDIMCols, UDIMRows: product.UDIMRows})
		}
	}
	return virtual, nil
}

func validateStudio(doc *Document, s ms.State, p m.Program) error {
	if err := ms.ValidateMetadata(s); err != nil {
		return err
	}
	if s.Doc.Domain == m.DomainCamera {
		_, err := p.Emit(m.CameraGLSL{})
		return err
	}
	if s.Shadows && m.IsBlended(s.Blend) {
		return &m.Diagnostic{Path: "shadows", Message: "Transparent and additive materials cannot cast solid shadows. Disable shadows or use masked coverage."}
	}
	layout, err := p.RendererLayout()
	if err != nil {
		return err
	}
	for _, slot := range layout.Samplers {
		if !slices.Contains([]string{"", "nearest", "linear"}, strings.ToLower(slot.Sampler.Asset)) {
			return &m.Diagnostic{Path: "parameters/" + slot.Sampler.Name, Message: "Choose Linear or Nearest for this sampler."}
		}
		if err := checkStudioTexture(doc, slot.Texture.Asset); err != nil {
			return &m.Diagnostic{Path: "parameters/" + slot.Texture.Name, Message: err.Error()}
		}
	}
	virtual, err := studioSamples(doc, s, p)
	if err != nil {
		return err
	}
	for _, pass := range studioPasses(s, p) {
		target := studioTarget(s, pass)
		target.VirtualSamples = virtual
		if _, err := p.Emit(target); err != nil {
			return err
		}
	}
	return nil
}

func checkStudioTexture(doc *Document, id string) error {
	if textures.IsEmbeddedBaked(id) {
		return authoring.CheckEmbeddedTexture(id)
	}
	id = ms.TextureID(id)
	switch id {
	case assets.TextureSquare, assets.TextureBlankSquare, assets.TexturePBRDefaultNormal, assets.TexturePBRDefaultMetallicRough:
		return nil
	}
	if id != "" && doc != nil && doc.Cache != nil && doc.Files != nil {
		cc, err := doc.Cache.Read(id)
		if err == nil && cc.IsTexture() && !cc.Missing && doc.Files.FileExists(cc.ContentPath()) {
			return nil
		}
	}
	return fmt.Errorf("missing texture %q, select a Texture ID from assets.list", id)
}

func cookMaterial(ctx context.Context, doc *Document, s ms.State) ([]byte, error) {
	return cookStudioAsset(ctx, doc, s, "preview/"+ms.Revision(s))
}

func cookStudioAsset(ctx context.Context, doc *Document, s ms.State, id string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, err := m.Compile(s.Doc)
	if err != nil {
		return nil, err
	}
	if err := validateStudio(doc, s, p); err != nil {
		return nil, err
	}
	return doc.CookStudio(ctx, s, id)
}
