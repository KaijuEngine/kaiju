// Package materialbuild cooks material documents into runtime assets. It is
// used by asset tools and live development, never by the game asset loader.
package materialbuild

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Options selects one requested permutation. ID is a stable project asset
// identifier, independent of the display name or document contents.
type Options struct {
	ID, IncludeDir            string
	Blend                     string // opaque (default), masked, transparent, additive
	Skinned, PBR, CastShadows bool
	TwoSided                  bool
	PrimaryDirectional        bool                        // optional slot-zero fast path for opaque and masked PBR
	ReceiverPlane             bool                        // match pbr_opaque per-tap shadow correction and unblended output
	UniformMaps               bool                        // include a Vulkan alternative for uniform stock PBR textures
	Picking                   bool                        // include a coverage-aware editor selection pass
	Diagnostic                *materials.DiagnosticOutput // private Studio replay only
	AlphaCutoff               matrix.Float
	Textures                  map[string]string // texture parameter ID -> asset
	Filters                   map[string]string // sampler ID -> Linear or Nearest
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
	// Keep shader eligibility and the cooked sampler slots in agreement.
	for i := range program.Reflection.Resources {
		r := &program.Reflection.Resources[i]
		if filter, ok := opt.Filters[r.Name]; ok && r.Type == materials.Sampler {
			r.Asset = filter
		}
	}
	layout, err := program.RendererLayout()
	if err != nil {
		return empty, err
	}
	data := rendering.MaterialData{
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
	if opt.TwoSided {
		name += "/two-sided"
	}
	stockPBR := opt.PBR && opt.Blend == "opaque" && program.MatchesStockPBR()
	if opt.PBR {
		name += "/pbr"
		// ReloadProgram retains the original material's shader metadata.
		// Never reuse its view buffer bindings across a capability change.
		if opt.Blend == "opaque" && !stockPBR {
			name += "/custom"
		}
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
	target := materials.RendererGLSL{
		Skinned: opt.Skinned, Blend: opt.Blend, TwoSided: opt.TwoSided,
		PBR: opt.PBR, AlphaCutoff: opt.AlphaCutoff, ReceiverPlane: opt.ReceiverPlane,
		PrimaryDirectional: opt.PrimaryDirectional,
	}
	if opt.Diagnostic != nil {
		if opt.CastShadows || opt.Picking {
			return empty, fmt.Errorf("diagnostic builds cannot include production variants")
		}
		target.DiagnosticOutput = opt.Diagnostic
		data.RenderPass, data.ShaderPipeline = "studio-probe.renderpass", "studio-probe.shaderpipeline"
	}
	payload := &rendering.MaterialProgram{Version: rendering.MaterialProgramVersion}
	if opt.Blend == "masked" {
		payload.AlphaCutoff = float32(opt.AlphaCutoff)
		if payload.AlphaCutoff == 0 {
			payload.AlphaCutoff = .5
		}
	}
	payload.Surface, err = compile(ctx, program, target, sd, opt.IncludeDir)
	if err != nil {
		return empty, err
	}
	if opt.UniformMaps && stockPBR && !opt.Skinned && opt.Diagnostic == nil && len(layout.Samplers) == 4 {
		// Leave the portable surface and all coverage passes unchanged.
		// Only the fragment reads the four packed colors and validity mask.
		uniform := target
		uniform.UniformMaps = true
		module, err := compileWithVertex(ctx, program, uniform, sd, opt.IncludeDir, payload.Surface.Vertex)
		if err != nil {
			return empty, err
		}
		payload.UniformSurface = &module
	}
	if opt.Diagnostic == nil && !materials.IsBlended(opt.Blend) {
		if ok, usesTime, usesView, usesLight := program.VertexMotionInputs(); ok {
			motion, motionData := target, sd
			motion.Motion = true
			motionData.Name += "/motion"
			module, err := compile(ctx, program, motion, motionData, opt.IncludeDir)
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
		shadow, err := compile(ctx, program, depth, depthData, opt.IncludeDir)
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
		pick, err := compile(ctx, program, target, sd, opt.IncludeDir)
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

func compile(ctx context.Context, p materials.Program, target materials.RendererGLSL, sd rendering.ShaderData, dir string) (rendering.MaterialModule, error) {
	return compileWithVertex(ctx, p, target, sd, dir, nil)
}

func compileWithVertex(ctx context.Context, p materials.Program, target materials.RendererGLSL, sd rendering.ShaderData, dir string, vertex []byte) (rendering.MaterialModule, error) {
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
		} else if vertex != nil {
			binary[stage] = vertex
			continue
		}
		cmd := exec.CommandContext(ctx, "glslc", "-O", "-I", dir, "-fshader-stage="+string(src.Stage), "-o", "-", "-")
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
		binary[stage] = code
	}
	sd.VertexSpv = sd.Name + ".vert.spv"
	sd.FragmentSpv = sd.Name + ".frag.spv"
	if err := rendering.ReflectShader(&sd, binary); err != nil {
		return empty, err
	}
	return rendering.MaterialModule{Shader: sd, Vertex: binary["Vertex"], Fragment: binary["Fragment"]}, nil
}
