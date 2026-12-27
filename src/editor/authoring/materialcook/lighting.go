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
)

// Refresh replaces only the generated program. Keep texture overrides, passes
// and authored values, including a quality candidate's own shader identity.
func Refresh(ctx context.Context, data *rendering.MaterialData, state ms.State) error {
	p := data.Program
	if p == nil || p.LightingVersion == rendering.MaterialLightingVersion {
		return nil
	}
	if p.Version != rendering.MaterialProgramVersion || p.LightingVersion != 0 ||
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
	next, err := Build(ctx, state.Doc, opt)
	if err != nil {
		return fmt.Errorf("rebuild %s for current lighting: %w", old.Name, err)
	}
	shader := &next.Program.Surface.Shader
	shader.Responses = state.Responses
	// Optimization can change which properties are active. Changing their
	// slots would reinterpret existing Stage overrides and gameplay responses.
	sameProperties := slices.EqualFunc(old.Properties, shader.Properties, func(a, b rendering.ShaderProperty) bool {
		a.Active, b.Active = false, false
		return reflect.DeepEqual(a, b)
	})
	if !sameProperties || shader.Name != old.Name || !reflect.DeepEqual(old.InstanceLayout, shader.InstanceLayout) ||
		!reflect.DeepEqual(old.Responses, shader.Responses) || !slices.Equal(old.SamplerLabels, shader.SamplerLabels) {
		return fmt.Errorf("%s: Studio graph does not match the saved shader or parameter layout", old.Name)
	}
	data.Program = next.Program
	return data.ValidateProgram()
}

// Upgrade returns a runtime-only product for a pre-upgrade Studio asset.
// Never replace the source, whose exact bytes can be part of a bake approval.
// Native assets, camera effects and current programs use the original bytes.
func Upgrade(ctx context.Context, raw []byte) ([]byte, bool, error) {
	var header struct {
		Program *struct{ LightingVersion int }
		Studio  *struct{}
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, false, err
	}
	if header.Program == nil || header.Studio == nil || header.Program.LightingVersion == rendering.MaterialLightingVersion {
		return raw, false, nil
	}
	var source struct {
		rendering.MaterialData
		Studio ms.State
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return nil, false, err
	}
	if err := Refresh(ctx, &source.MaterialData, source.Studio); err != nil {
		return nil, false, err
	}
	product, err := json.Marshal(source)
	return product, true, err
}
