package mesh_terrain

import (
	"slices"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// ModifierOutput writes one scalar channel from the same projection or
// texture sample as the surface displacement. Zero scale means identity.
// Optional opacity distinguishes a muted channel from the default full mix.
type ModifierOutput struct {
	WaterBank matrix.Float  `json:"waterBank,omitempty"`
	WaterEdge matrix.Float  `json:"waterEdge,omitempty"`
	Channel   string        `json:"channel"`
	Source    string        `json:"source,omitempty"`
	Value     matrix.Float  `json:"value,omitempty"`
	Scale     matrix.Float  `json:"scale,omitempty"`
	Bias      matrix.Float  `json:"bias,omitempty"`
	Blend     string        `json:"blend,omitempty"`
	Opacity   *matrix.Float `json:"opacity,omitempty"`
	Invert    bool          `json:"invert,omitempty"`
}

func (op *Operation) CheckOutputs() error {
	if len(op.Outputs) == 0 {
		return nil
	}
	if len(op.Outputs) > 128 || !slices.Contains(ToolControls(op.Tool), "outputs") {
		return localization.Errorf("choose a modifier supporting up to 128 output channels")
	}
	names := map[string]bool{op.Channel: true}
	if op.Tool == "water" {
		names[waterChannel(*op)] = true
	}
	for i, out := range op.Outputs {
		if out.WaterBank != 0 || out.WaterEdge != 0 {
			if op.Tool != "water" || !validNumber(out.WaterBank) || !validNumber(out.WaterEdge) || min(out.WaterBank, out.WaterEdge) < 0 {
				return localization.Errorf("output %d requires Water with nonnegative bank width and offset", i+1)
			}
		}
		if strings.TrimSpace(out.Channel) == "" || names[out.Channel] {
			return localization.Errorf("output %d needs a unique channel name", i+1)
		}
		names[out.Channel] = true
		if out.Blend != "" && !slices.Contains(ToolChoices(op.Tool, "opWeightBlend"), out.Blend) {
			return localization.Errorf("invalid output blend %q", out.Blend)
		}
		if !validNumber(out.Value) || !validNumber(out.Scale) || !validNumber(out.Bias) || out.Opacity != nil && (!validNumber(*out.Opacity) || *out.Opacity < 0 || *out.Opacity > 1) {
			return localization.Errorf("output %d needs finite settings and opacity in [0,1]", i+1)
		}
		switch out.Source {
		case "", "sample", "constant", "coverage":
		default:
			if op.Tool == "texture" {
				if textureIndex(out.Source) < 0 && out.Source != "height" {
					return localization.Errorf("texture output %d expects sample, coverage, constant, height, red, green, blue or alpha", i+1)
				}
				continue
			}
			if op.Tool != "mesh" && op.Tool != "brush" && op.Tool != "boolean" {
				return localization.Errorf("%s output needs sample, coverage or constant", op.Tool)
			}
		}
	}
	return nil
}

type outputWriter struct {
	ModifierOutput
	input          []matrix.Float
	raster         *Raster
	textureChannel int // -1 for scalar height or 0..3 for RGBA
}

func outputWriters(m, src *Mesh, op *Operation) ([]outputWriter, error) {
	if len(op.Outputs) == 0 {
		return nil, nil
	}
	if m.Weights == nil {
		m.Weights = map[string][]matrix.Float{}
	}
	writers := make([]outputWriter, len(op.Outputs))
	for i, out := range op.Outputs {
		writers[i].ModifierOutput = out
		if m.Weights[out.Channel] == nil {
			if len(m.Weights) >= 128 {
				return nil, localization.Errorf("too many output channels")
			}
			m.Weights[out.Channel] = make([]matrix.Float, len(m.Positions))
		}
		switch out.Source {
		case "", "sample", "constant", "coverage":
		default:
			if op.Tool == "texture" {
				writers[i].raster = op.Raster
				writers[i].textureChannel = textureIndex(out.Source)
				continue
			}
			if src == nil {
				return nil, localization.Errorf("output %s needs a source mesh", out.Channel)
			}
			values, err := readModifierChannel(&Operation{WeightSource: out.Source, Channel: out.Channel}, src)
			if err != nil {
				return nil, err
			}
			writers[i].input = values
		}
	}
	return writers, nil
}

func (w *outputWriter) write(m *Mesh, i int, sample, coverage matrix.Float, ids [3]uint32, bary matrix.Vec3) {
	if w.input != nil {
		sample = 0
		for j, v := range ids {
			sample += w.input[v] * bary[j]
		}
	} else if w.Source == "constant" {
		sample = w.Value
	} else if w.Source == "coverage" {
		sample = 1
	}
	if w.Scale != 0 {
		sample *= w.Scale
	}
	sample += w.Bias
	if w.Invert {
		sample = 1 - sample
	}
	if w.Opacity != nil {
		coverage *= *w.Opacity
	}
	out := m.Weights[w.Channel]
	out[i] = writeWeight(out[i], sample, coverage, w.Blend)
}
