// Package materialbuild cooks material documents into runtime assets. It is
// used by asset tools and live development, never by the game asset loader.
package materialbuild

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Options selects one requested permutation. ID is a stable project asset
// identifier, independent of the display name or document contents.
type Options struct {
	Topology       string
	ID, IncludeDir string
	// Optional for batches sharing a known set of renderer headers.
	StageCache                *StageCache
	IncludeDigest             [32]byte
	Blend                     string // opaque (default), masked, transparent, additive
	Skinned, PBR, CastShadows bool
	TwoSided                  bool
	ReceiverPlane             bool                        // match pbr_opaque per-tap shadow correction and unblended output
	Picking                   bool                        // include a coverage-aware editor selection pass
	Diagnostic                *materials.DiagnosticOutput // private Studio replay only
	AlphaCutoff               matrix.Float
	Textures                  map[string]string                   // texture parameter ID -> asset
	Filters                   map[string]string                   // sampler ID -> Linear or Nearest
	VirtualTextures           map[string]materials.VirtualTexture // texture asset ID -> streaming product
}

// StageCache shares compiler output across materials, never their editable
// properties, names or reflection. Limit the cache even in long sessions.
type StageCache struct {
	mu    sync.Mutex
	code  map[stageKey][]byte
	bytes int
}

type stageKey struct {
	headers, source [32]byte
	stage           string
}

func (c *StageCache) lookup(k stageKey) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.code[k])
}

func (c *StageCache) store(k stageKey, code []byte) {
	const budget = 16 << 20
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(code) > budget || c.code[k] != nil {
		return
	}
	if c.code == nil || c.bytes+len(code) > budget {
		c.code = make(map[stageKey][]byte)
		c.bytes = 0
	}
	c.code[k] = slices.Clone(code)
	c.bytes += len(code)
}

// Build returns a self-contained, JSON-serializable MaterialData with no
// external source or SPIR-V references. Stock passes, pipelines and texture
// assets are resolved by the target game's asset database.
func Build(ctx context.Context, doc materials.Document, opt Options) (rendering.MaterialData, error) {
	var empty rendering.MaterialData
	if strings.TrimSpace(opt.ID) == "" || opt.IncludeDir == "" {
		return empty, fmt.Errorf("material build requires ID and renderer include directory")
	}
	if opt.Blend == "" {
		opt.Blend = "opaque"
	}
	if opt.CastShadows && materials.IsBlended(opt.Blend) {
		return empty, fmt.Errorf("%s materials cannot cast solid shadows, use masked coverage", opt.Blend)
	}
	program, err := materials.Compile(doc)
	if err != nil {
		return empty, err
	}
	layout, err := program.RendererLayout()
	if err != nil {
		return empty, err
	}
	if opt.Topology != "" && opt.Topology != "Lines" && opt.Topology != "Points" {
		return empty, fmt.Errorf("unsupported mesh topology %q", opt.Topology)
	}
	data := rendering.MaterialData{Topology: opt.Topology,
		RenderPass: "opaque.renderpass", ShaderPipeline: "basic.shaderpipeline",
		TwoSided: opt.TwoSided,
		IsLit:    opt.PBR || doc.Domain == materials.DomainLighting, ReceivesShadows: opt.PBR, CastsShadows: opt.CastShadows,
	}
	switch opt.Blend {
	case "opaque":
		if opt.ReceiverPlane {
			data.ShaderPipeline = "pbr_opaque.shaderpipeline"
		}
	case "additive":
		// The existing HDR additive pass loads scene color and tests opaque depth.
		data.RenderPass = "vfx_additive.renderpass"
		data.ShaderPipeline = "vfx_additive.shaderpipeline"
	case "transparent":
		data.RenderPass = "transparent.renderpass"
		data.ShaderPipeline = "basic_transparent.shaderpipeline"
	case "masked":
		data.ShaderPipeline = "pbr_masked.shaderpipeline"
	}
	name := "material/" + opt.ID + "/"
	if opt.Skinned {
		name += "skinned/"
	} else {
		name += "static/"
	}
	name += opt.Blend
	if opt.Topology != "" {
		name += "/" + opt.Topology
	}
	if opt.TwoSided {
		name += "/two-sided"
	}
	if opt.PBR {
		name += "/pbr"
	}
	if opt.ReceiverPlane {
		name += "/receiver-plane"
	}
	sd := rendering.ShaderData{Name: name}
	labels := make(map[string]string, len(doc.Parameters))
	for _, p := range doc.Parameters {
		labels[p.ID] = p.Label
	}
	for _, a := range layout.Attributes {
		label := labels[a.Name]
		if label == "" {
			label = a.Name
		}
		f := rendering.ShaderProperty{ID: a.Name, Location: a.Location, Type: a.Type, Label: label, Color: a.Color, Boolean: a.Boolean, Visible: true, Parameter: true}
		for _, v := range a.Default {
			f.Default = append(f.Default, float64(v))
		}
		sd.Properties = append(sd.Properties, f)
	}
	sd.InstanceLayout, err = rendering.MaterialRecord(sd.Properties)
	if err != nil {
		return empty, err
	}
	if opt.PBR {
		sd.InstanceLayout.AppendReceiverFlags()
	}
	for i, pair := range layout.Samplers {
		id := pair.Texture.Name
		slot := id
		if (i > 0 && layout.Samplers[i-1].Texture.Name == id) || (i+1 < len(layout.Samplers) && layout.Samplers[i+1].Texture.Name == id) {
			slot += ":" + pair.Sampler.Name
		}
		asset := pair.Texture.Asset
		if v, ok := opt.Textures[id]; ok {
			asset = v
		}
		if asset == "" {
			return empty, fmt.Errorf("parameters/%s: missing texture asset", id)
		}
		filter := pair.Sampler.Asset
		if v, ok := opt.Filters[pair.Sampler.Name]; ok {
			filter = v
		}
		switch strings.ToLower(filter) {
		case "linear", "":
			filter = "Linear"
		case "nearest":
			filter = "Nearest"
		default:
			return empty, fmt.Errorf("parameters/%s: unsupported sampler %q", pair.Sampler.Name, filter)
		}
		sd.SamplerLabels = append(sd.SamplerLabels, slot)
		data.Textures = append(data.Textures, rendering.MaterialTextureData{Label: slot, Texture: asset, Filter: filter})
	}
	target := materials.RendererGLSL{Points: opt.Topology == "Points", Skinned: opt.Skinned, Blend: opt.Blend, TwoSided: opt.TwoSided, PBR: opt.PBR, AlphaCutoff: opt.AlphaCutoff, ReceiverPlane: opt.ReceiverPlane}
	if opt.Diagnostic != nil {
		if opt.CastShadows || opt.Picking {
			return empty, fmt.Errorf("diagnostic builds cannot include production variants")
		}
		target.DiagnosticOutput = opt.Diagnostic
		data.RenderPass, data.ShaderPipeline = "studio-probe.renderpass", "studio-probe.shaderpipeline"
	}
	payload := &rendering.MaterialProgram{
		Version: rendering.MaterialProgramVersion, LightingVersion: rendering.MaterialLightingVersion,
	}
	if program.Modules[1].SamplesRVT() {
		payload.RVTVersion = rendering.MaterialRVTVersion
	}
	payload.VirtualTextures, err = VirtualBindings(data.Textures, layout, opt.VirtualTextures)
	if err != nil {
		return empty, err
	}
	for _, binding := range payload.VirtualTextures {
		src := data.Textures[binding.Slot]
		target.VirtualSamples = append(target.VirtualSamples, materials.VirtualSample{Slot: binding.Slot, Nearest: src.Filter == "Nearest", UDIMCols: binding.UDIMCols, UDIMRows: binding.UDIMRows})
		table := rendering.MaterialTextureData{Label: src.Label + ":vtTable", Texture: src.Texture, Filter: "Nearest"}
		atlas := rendering.MaterialTextureData{Label: src.Label + ":vtAtlas", Texture: src.Texture, Filter: "Linear"}
		data.Textures = append(data.Textures, table, atlas)
		sd.SamplerLabels = append(sd.SamplerLabels, table.Label, atlas.Label)
	}
	if opt.Topology == "" {
		payload.RaySurface = program.RaySurface(layout, target)
	}
	payload.RVTWriter, err = program.RVTWriter(layout)
	if err != nil {
		return empty, err
	}
	payload.Surface, err = compile(ctx, program, target, sd, &opt)
	if err != nil {
		return empty, err
	}
	streams := slices.ContainsFunc(payload.VirtualTextures, func(b rendering.VirtualTextureBinding) bool { return !b.Resident })
	if (streams || program.Modules[1].SamplesRVT()) && opt.Diagnostic == nil {
		feedback := target
		feedback.VirtualFeedback = true
		module, err := compile(ctx, program, feedback, sd, &opt)
		if err != nil {
			return empty, err
		}
		payload.VirtualFeedback = &module
	}
	if opt.Topology == "" && opt.Diagnostic == nil && !materials.IsBlended(opt.Blend) {
		if ok, usesTime, usesView, usesLight := program.VertexMotionInputs(); ok {
			motion, motionData := target, sd
			motion.Motion = true
			motionData.Name += "/motion"
			module, err := compile(ctx, program, motion, motionData, &opt)
			if err != nil {
				return empty, err
			}
			payload.Motion = &module
			payload.MotionTime, payload.MotionView, payload.MotionLight = usesTime, usesView, usesLight
		}
	}
	if opt.CastShadows {
		depth, depthData := target, sd
		depth.Shadow = true
		depthData.Name += "/shadow"
		shadow, err := compile(ctx, program, depth, depthData, &opt)
		if err != nil {
			return empty, err
		}
		payload.Shadow = &shadow
	}
	if opt.Picking {
		target.Picking = true
		sd.Name += "/pick"
		// One trailing ID follows the exact surface record. The draw
		// adapter supplies it directly, outside the editable parameters.
		sd.DrawInstanceData = "material_pick"
		sd.Properties = nil
		pick, err := compile(ctx, program, target, sd, &opt)
		if err != nil {
			return empty, err
		}
		payload.Picking = &pick
	}
	data.Program = payload
	if err := data.ValidateProgram(); err != nil {
		return empty, err
	}
	return data, nil
}

func compile(ctx context.Context, p materials.Program, target materials.RendererGLSL, sd rendering.ShaderData, opt *Options) (rendering.MaterialModule, error) {
	var empty rendering.MaterialModule
	sources, err := p.Emit(target)
	if err != nil {
		return empty, err
	}
	binary := make(map[string][]byte, 2)
	for _, src := range sources {
		stage := "Vertex"
		if src.Stage == materials.Fragment {
			stage = "Fragment"
		}
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		var key stageKey
		cache := opt.StageCache != nil && opt.IncludeDigest != [32]byte{}
		if cache {
			key = stageKey{opt.IncludeDigest, sha256.Sum256([]byte(src.Code)), stage}
			if code := opt.StageCache.lookup(key); code != nil {
				binary[stage] = code
				continue
			}
		}
		cmd := exec.CommandContext(ctx, "glslc", "-O", "-I", opt.IncludeDir, "-fshader-stage="+string(src.Stage), "-o", "-", "-")
		cmd.Stdin = strings.NewReader(src.Code)
		code, err := cmd.Output()
		if err != nil {
			if ctx.Err() != nil {
				return empty, ctx.Err()
			}
			if exit, ok := err.(*exec.ExitError); ok {
				msg := strings.TrimSpace(string(exit.Stderr))
				// glslc reports stdin as <stdin>:line: ...
				if parts := strings.SplitN(msg, ":", 3); len(parts) == 3 {
					if line, e := strconv.Atoi(parts[1]); e == nil && len(src.Lines[line]) != 0 {
						msg = strings.Join(src.Lines[line], ", ") + ": " + msg
					}
				}
				err = fmt.Errorf("%w: %s", err, msg)
			}
			return empty, fmt.Errorf("%s %s: glslc: %w", sd.Name, stage, err)
		}
		if cache {
			opt.StageCache.store(key, code)
		}
		binary[stage] = code
	}
	sd.VertexSpv = sd.Name + ".vert.spv"
	sd.FragmentSpv = sd.Name + ".frag.spv"
	if err := rendering.ReflectShader(&sd, binary); err != nil {
		return empty, err
	}
	return rendering.MaterialModule{Shader: sd, Vertex: binary["Vertex"], Fragment: binary["Fragment"]}, nil
}
