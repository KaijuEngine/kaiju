// Copyright (c) 2015-present Brent Farris. MIT License.
package materialcook

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func checkRVT(version int, textures []rendering.MaterialTextureData) bool {
	return version != rendering.MaterialRVTVersion && len(textures) >= 2 && textures[0].Label == "vt0Table" && textures[1].Label == "vt1Atlas"
}

// Refresh replaces only the generated program. Keep texture overrides, passes
// and authored values, including a quality candidate's own shader identity.
func Refresh(ctx context.Context, data *rendering.MaterialData, state ms.State) error {
	p := data.Program
	if p == nil || p.LightingVersion == rendering.MaterialLightingVersion && !checkRVT(p.RVTVersion, data.Textures) {
		return nil
	}
	products := make(map[string]materials.VirtualTexture)
	for _, b := range p.VirtualTextures {
		if b.Slot < 0 || b.Slot >= len(data.Textures) {
			return fmt.Errorf("invalid streamed texture slot %d", b.Slot)
		}
		products[data.Textures[b.Slot].Texture] = materials.VirtualTexture{
			Width: b.Width, Height: b.Height, TextureID: b.TextureID, Linear: b.Linear,
			UDIMCols: b.UDIMCols, UDIMRows: b.UDIMRows,
		}
	}
	return RefreshVirtual(ctx, data, state, products)
}

// RefreshVirtual regenerates the private streaming ABI when a texture import
// setting changes, including when the last streamed texture becomes ordinary.
func RefreshVirtual(ctx context.Context, data *rendering.MaterialData, state ms.State, products map[string]materials.VirtualTexture) error {
	p := data.Program
	if p == nil {
		return nil
	}
	public := len(data.Textures) - 2*len(p.VirtualTextures)
	if public < 0 || public > len(p.Surface.Shader.SamplerLabels) {
		return fmt.Errorf("invalid Studio texture layout")
	}
	slots := data.Textures[:public]
	inspectRVT := checkRVT(p.RVTVersion, slots)
	if !inspectRVT && p.LightingVersion == rendering.MaterialLightingVersion && len(p.VirtualTextures) == 0 &&
		!slices.ContainsFunc(slots, func(tex rendering.MaterialTextureData) bool { _, ok := products[tex.Texture]; return ok }) {
		return nil
	}
	var layout materials.RendererLayout
	rebuildRVT := false
	if public > 0 {
		graph, err := materials.Compile(state.Doc)
		if err != nil {
			return err
		}
		layout, err = graph.RendererLayout()
		if err != nil {
			return err
		}
		// The legacy named-volume graph uses the same slot labels with an
		// explicit 32x32 lookup. It has no RVT Sample operation to upgrade.
		rebuildRVT = inspectRVT && graph.Modules[1].SamplesRVT()
		if rebuildRVT && p.RVTVersion != 0 {
			return fmt.Errorf("unsupported RVT material version %d", p.RVTVersion)
		}
	}
	bindings, err := materialbuild.VirtualBindings(slots, layout, products)
	if err != nil {
		return err
	}
	if !rebuildRVT && p.LightingVersion == rendering.MaterialLightingVersion && slices.Equal(p.VirtualTextures, bindings) {
		return nil
	}
	if p.Version != rendering.MaterialProgramVersion || p.LightingVersion < 0 || p.LightingVersion > rendering.MaterialLightingVersion ||
		state.Doc.Version != materials.Version || state.Doc.Domain == materials.DomainCamera {
		return fmt.Errorf("unsupported Studio material or lighting version")
	}
	if err := ms.ValidateMetadata(state); err != nil {
		return err
	}
	old := p.Surface.Shader
	variant := "/static/"
	if state.Skinned {
		variant = "/skinned/"
	}
	name, ok := strings.CutPrefix(old.Name, "material/")
	i := strings.LastIndex(name, variant)
	if !ok || i <= 0 {
		return fmt.Errorf("invalid Studio shader identity %q", old.Name)
	}
	opt := Options(state, name[:i])
	opt.ReceiverPlane = strings.HasSuffix(old.Name, "/receiver-plane")
	opt.Picking = p.Picking != nil
	opt.VirtualTextures = products
	if public > 0 {
		opt.Textures, opt.Filters = map[string]string{}, map[string]string{}
		for i, sampler := range layout.Samplers {
			opt.Textures[sampler.Texture.Name] = slots[i].Texture
			opt.Filters[sampler.Sampler.Name] = slots[i].Filter
		}
	}
	next, err := Build(ctx, state.Doc, opt)
	if err != nil {
		return fmt.Errorf("rebuild Studio material %s: %w", old.Name, err)
	}
	shader := &next.Program.Surface.Shader
	shader.Responses = state.Responses
	if next.Program.VirtualFeedback != nil {
		next.Program.VirtualFeedback.Shader.Responses = state.Responses
	}
	// Optimization can change which properties are active. Changing their
	// slots would reinterpret existing Stage overrides and gameplay responses.
	sameProperties := slices.EqualFunc(old.Properties, shader.Properties, func(a, b rendering.ShaderProperty) bool {
		a.Active, b.Active = false, false
		return reflect.DeepEqual(a, b)
	})
	sameLayout := reflect.DeepEqual(old.InstanceLayout, shader.InstanceLayout)
	if !sameLayout && p.LightingVersion < 3 && shader.InstanceLayout.ReceiverFlags {
		// Version 3 appends one private receiver word. Compare every public
		// byte, including offsets and inactive slots, against the old asset.
		prior := *shader.InstanceLayout
		prior.Attributes = prior.Attributes[:len(prior.Attributes)-1]
		prior.Stride -= 4
		prior.ReceiverFlags = false
		sameLayout = reflect.DeepEqual(old.InstanceLayout, &prior)
	}
	if !sameProperties || shader.Name != old.Name || !sameLayout ||
		!reflect.DeepEqual(old.Responses, shader.Responses) || len(shader.SamplerLabels) < public ||
		!slices.Equal(old.SamplerLabels[:public], shader.SamplerLabels[:public]) || !slices.Equal(next.Textures[:public], slots) {
		return fmt.Errorf("%s: Studio graph does not match the saved shader or parameter layout", old.Name)
	}
	replacement := *data
	replacement.Program, replacement.Textures = next.Program, next.Textures
	if err := replacement.ValidateProgram(); err != nil {
		return err
	}
	*data = replacement
	return nil
}

// UpgradeVirtual returns a derived program and the original Studio source.
// Native materials, camera effects and unrelated assets pass through unchanged.
func UpgradeVirtual(ctx context.Context, raw []byte, products map[string]materials.VirtualTexture) ([]byte, bool, error) {
	return upgradeStudio(ctx, raw, products, false)
}

func upgradeStudio(ctx context.Context, raw []byte, products map[string]materials.VirtualTexture, preserveStreaming bool) ([]byte, bool, error) {
	var header struct {
		Program *struct {
			LightingVersion int
			RVTVersion      int
			VirtualTextures []rendering.VirtualTextureBinding
		}
		Textures []rendering.MaterialTextureData
		Studio   *struct{}
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, false, err
	}
	if header.Program == nil || header.Studio == nil {
		return raw, false, nil
	}
	if !checkRVT(header.Program.RVTVersion, header.Textures) && header.Program.LightingVersion == rendering.MaterialLightingVersion && (preserveStreaming || len(header.Program.VirtualTextures) == 0) &&
		!slices.ContainsFunc(header.Textures, func(tex rendering.MaterialTextureData) bool { _, ok := products[tex.Texture]; return ok }) {
		return raw, false, nil
	}
	var source struct {
		rendering.MaterialData
		Studio *ms.State
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, false, err
	}
	original := source.Program
	if original == nil || source.Studio == nil {
		return raw, false, nil
	}
	var err error
	if preserveStreaming {
		err = Refresh(ctx, &source.MaterialData, *source.Studio)
	} else {
		err = RefreshVirtual(ctx, &source.MaterialData, *source.Studio, products)
	}
	if err != nil {
		return nil, false, err
	}
	if original == source.Program {
		return raw, false, nil
	}
	// Retain unknown editor metadata and the complete artist-owned graph.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, false, err
	}
	if fields["Program"], err = json.Marshal(source.Program); err != nil {
		return nil, false, err
	}
	if fields["Textures"], err = json.Marshal(source.Textures); err != nil {
		return nil, false, err
	}
	product, err := json.Marshal(fields)
	return product, true, err
}

// Upgrade returns a runtime-only product for a pre-upgrade Studio asset.
// Never replace the source, whose exact bytes can be part of a bake approval.
// Native assets, camera effects and current programs use the original bytes.
func Upgrade(ctx context.Context, raw []byte) ([]byte, bool, error) {
	return upgradeStudio(ctx, raw, nil, true)
}
