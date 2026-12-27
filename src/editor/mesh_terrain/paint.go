package mesh_terrain

import (
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

func editAttribute(m *Mesh, op Operation) error {
	if strings.TrimSpace(op.Channel) == "" {
		return fmt.Errorf("attribute editor needs a channel name")
	}
	src, exists := m.Weights[op.Channel]
	switch op.Brush.Action {
	case "add", "", "fill", "height", "slope":
		if exists && op.Brush.Action == "add" {
			return fmt.Errorf("channel %q already exists", op.Channel)
		}
		if m.Weights == nil {
			m.Weights = make(map[string][]matrix.Float)
		}
		if !exists {
			src = make([]matrix.Float, len(m.Positions))
			m.Weights[op.Channel] = src
		}
		if op.Brush.Action == "slope" && len(m.Normals) == 0 {
			m.RecalculateNormals()
		}
		for i := range src {
			switch op.Brush.Action {
			case "height":
				src[i] = attributeRamp(m.Positions[i].Y(), op.Value, op.Strength)
			case "slope":
				degrees := matrix.Rad2Deg(matrix.Acos(matrix.Clamp(m.Normals[i].Y(), -1, 1)))
				src[i] = attributeRamp(degrees, op.Value, op.Strength)
			default:
				src[i] = matrix.Clamp(op.Value, 0, 1)
			}
		}
		return nil
	}
	if !exists {
		return fmt.Errorf("channel %q does not exist", op.Channel)
	}
	switch op.Brush.Action {
	case "delete":
		delete(m.Weights, op.Channel)
	case "rename", "copy":
		if _, exists := m.Weights[op.Brush.Name]; exists || strings.TrimSpace(op.Brush.Name) == "" {
			return fmt.Errorf("choose an unused destination channel")
		}
		if op.Brush.Action == "rename" {
			delete(m.Weights, op.Channel)
			m.Weights[op.Brush.Name] = src
		} else {
			m.Weights[op.Brush.Name] = slices.Clone(src)
		}
	case "invert":
		for i, v := range src {
			src[i] = 1 - matrix.Clamp(v, 0, 1)
		}
	case "pack":
		// Keep the named channel intact. A pack operation above a paint
		// layer will replay with the edited weights each time it is built.
		components, err := colorComponents(op.Brush.Channels, "r")
		if err != nil {
			return err
		}
		ensureVertexColors(m)
		for i, value := range src {
			for j, on := range components {
				if on {
					m.Colors[i][j] = float32(matrix.Clamp(value, 0, 1))
				}
			}
		}
	case "normalize":
		if len(src) > 0 {
			lo, hi := slices.Min(src), slices.Max(src)
			if hi > lo {
				for i, v := range src {
					src[i] = (v - lo) / (hi - lo)
				}
			}
		}
	default:
		return fmt.Errorf("unknown attribute action %q", op.Brush.Action)
	}
	return nil
}

// Signed width permits descending ramps, for example grass that fades out
// as the terrain gets steeper. A zero width selects a hard threshold.
func attributeRamp(value, start, width matrix.Float) matrix.Float {
	if width == 0 {
		if value >= start {
			return 1
		}
		return 0
	}
	t := matrix.Clamp((value-start)/width, 0, 1)
	return t * t * (3 - 2*t)
}

func paintBrush(m, base *Mesh, op Operation, region []brushVertex) error {
	restore := op.Tool == "paintErase" || op.Strength < 0 && op.Tool != "paintSmooth" && op.Mode != "smooth"
	if restore && !sameBrushTopology(m, base) {
		return fmt.Errorf("paint erase requires unchanged layer topology, start a new paint layer after topology edits")
	}
	if op.Tool == "vertexPaint" {
		return paintColors(m, base, op, region, restore)
	}
	if strings.TrimSpace(op.Channel) == "" {
		return fmt.Errorf("attribute paint needs a channel name")
	}
	weights, exists := m.Weights[op.Channel]
	if !exists {
		if op.Tool == "paintSmooth" {
			return fmt.Errorf("cannot smooth missing channel %q", op.Channel)
		}
		if m.Weights == nil {
			m.Weights = make(map[string][]matrix.Float)
		}
		weights = make([]matrix.Float, len(m.Positions))
		m.Weights[op.Channel] = weights
	}
	if op.Tool == "paintSmooth" {
		smoothField(op, region, func(i int) *matrix.Float { return &weights[i] })
		return nil
	}
	for _, v := range region {
		target := matrix.Clamp(op.Value, 0, 1)
		if restore {
			target = 0
			if initial, ok := base.Weights[op.Channel]; ok {
				target = initial[v.id]
			}
		}
		weights[v.id] = matrix.Lerp(weights[v.id], target, min(1, v.weight*matrix.Abs(op.Strength)))
	}
	return nil
}

func smoothField[T ~float32 | ~float64](op Operation, region []brushVertex, value func(int) *T) {
	next := make([]T, len(region))
	for range max(1, op.Iterations) {
		for i, v := range region {
			next[i] = *value(v.id)
			if len(v.neighbors) == 0 {
				continue
			}
			var sum T
			for _, n := range v.neighbors {
				sum += *value(n)
			}
			avg := sum / T(len(v.neighbors))
			next[i] = matrix.Lerp(next[i], avg, T(min(1, v.weight*matrix.Abs(op.Strength))))
		}
		for i, v := range region {
			*value(v.id) = next[i]
		}
	}
}

func colorComponents(channels, fallback string) ([4]bool, error) {
	if channels == "" {
		channels = fallback
	}
	var component [4]bool
	for _, ch := range strings.ToLower(channels) {
		i := strings.IndexRune("rgba", ch)
		if i == -1 {
			return component, fmt.Errorf("unknown vertex color component %q", ch)
		}
		component[i] = true
	}
	return component, nil
}

func ensureVertexColors(m *Mesh) {
	if len(m.Colors) == 0 {
		m.Colors = make([]matrix.Color, len(m.Positions))
		for i := range m.Colors {
			m.Colors[i] = matrix.ColorWhite()
		}
	}
}

func paintColors(m, base *Mesh, op Operation, region []brushVertex, restore bool) error {
	component, err := colorComponents(op.Brush.Channels, "rgba")
	if err != nil {
		return err
	}
	ensureVertexColors(m)
	if op.Mode == "smooth" {
		for j, on := range component {
			if on {
				smoothField(op, region, func(i int) *float32 { return &m.Colors[i][j] })
			}
		}
		return nil
	}
	for _, v := range region {
		target := op.Color
		if restore {
			target = matrix.ColorWhite()
			if len(base.Colors) > 0 {
				target = base.Colors[v.id]
			}
		}
		for j, on := range component {
			if on {
				c := &m.Colors[v.id][j]
				*c = matrix.Lerp(*c, target[j], float32(min(1, v.weight*matrix.Abs(op.Strength))))
			}
		}
	}
	return nil
}
