package mesh_terrain

import (
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

var colorUtilities = []string{"paintAll", "eraseAll", "fillBlack", "fillWhite", "blendSeams", "fillChannels", "invertChannels", "copyChannels", "swapChannels", "copyWeight"}

// ColorUtility actions are evaluated once over the complete color buffer.
// They are not pointer gestures and do not use the current brush footprint.
func (op Operation) ColorUtility() bool {
	return op.Tool == "vertexPaint" && slices.Contains(colorUtilities, op.Mode)
}

func checkVertexPaint(b BrushOptions) error {
	if !validVector(b.Eye) || !validNumber(b.FaceAngle) || b.FaceAngle < 0 || b.FaceAngle > 180 {
		return fmt.Errorf("invalid paint eye or angle (expected 0..180 degrees)")
	}
	for _, component := range b.EraseColor {
		if !validNumber(component) {
			return fmt.Errorf("invalid erase color")
		}
	}
	for _, field := range []struct{ id, value string }{
		{"brushColorBlend", b.ColorBlend}, {"brushSecondary", b.Secondary}, {"brushSourceComponent", b.SourceComponent},
		{"brushSymmetry", b.Symmetry},
		{"brushTargetComponent", b.TargetComponent}, {"brushVisibility", b.Visibility}, {"brushPaintView", b.PaintView},
	} {
		if field.value != "" && !slices.Contains(ToolChoices("vertexPaint", field.id), field.value) {
			return fmt.Errorf("invalid %s: %q", field.id, field.value)
		}
	}
	return nil
}

func applyColorUtility(m *Mesh, op Operation) error {
	if len(m.Positions) == 0 {
		return fmt.Errorf("vertex colors require a surface")
	}
	channels, err := colorComponents(op.Brush.Channels, "rgba")
	if err != nil {
		return err
	}
	source, target := 0, 1
	if op.Brush.SourceComponent != "" {
		source = strings.Index("rgba", op.Brush.SourceComponent)
	}
	if op.Brush.TargetComponent != "" {
		target = strings.Index("rgba", op.Brush.TargetComponent)
	}
	if source < 0 || target < 0 {
		return fmt.Errorf("expected one color component")
	}
	weights := m.Weights[op.Channel]
	if op.Mode == "copyWeight" && len(weights) == 0 {
		return fmt.Errorf("missing weight channel %q", op.Channel)
	}
	vertices, _, err := op.paintScope(m)
	if err != nil {
		return err
	}
	ensureVertexColors(m)
	if op.Mode == "blendSeams" {
		var selected []brushVertex
		for i, on := range vertices {
			if on {
				selected = append(selected, brushVertex{id: i, weight: 1})
			}
		}
		softenColors(m, selected, channels, 1)
		return nil
	}
	for i, c := range m.Colors {
		if vertices != nil && !vertices[i] {
			continue
		}
		if op.Mode == "swapChannels" {
			c[source], c[target] = c[target], c[source]
			m.Colors[i] = c
			continue
		}
		for j, on := range channels {
			if !on {
				continue
			}
			var value float32
			switch op.Mode {
			case "paintAll":
				value = op.Color[j]
			case "eraseAll":
				value = op.Brush.EraseColor[j]
			case "fillBlack":
				if j == 3 {
					value = 1
				}
			case "fillWhite":
				value = 1
			case "invertChannels":
				value = 1 - c[j]
			case "fillChannels":
				value = float32(op.Value)
			case "copyChannels":
				value = c[source]
			case "copyWeight":
				value = float32(weights[i])
			}
			m.Colors[i][j] = max(0, min(1, value))
		}
	}
	return nil
}

// Coincident corners can differ because of UVs, normals, or hard paint.
// Read the complete set before assigning any of its averaged colors.
func softenColors(m *Mesh, region []brushVertex, channels [4]bool, strength matrix.Float) {
	type bucket struct {
		sum   matrix.Color
		count int
	}
	grouped := make(map[matrix.Vec3]bucket)
	if region != nil {
		for _, v := range region {
			grouped[m.Positions[v.id]] = bucket{}
		}
	}
	for i, p := range m.Positions {
		b, ok := grouped[p]
		if !ok && region != nil {
			continue
		}
		for j, c := range m.Colors[i] {
			b.sum[j] += c
		}
		b.count++
		grouped[p] = b
	}
	blend := func(i int, w matrix.Float) {
		b := grouped[m.Positions[i]]
		if b.count < 2 {
			return
		}
		for j, on := range channels {
			if on {
				m.Colors[i][j] = matrix.Lerp(m.Colors[i][j], b.sum[j]/float32(b.count), float32(min(1, w*strength)))
			}
		}
	}
	if region == nil {
		for i := range m.Positions {
			blend(i, 1)
		}
	} else {
		for _, v := range region {
			blend(v.id, v.weight)
		}
	}
}

func paintBlend(background, foreground matrix.Color, amount float32, mode string) matrix.Color {
	out := background
	if mode == "mix" {
		// Straight alpha source-over, with opacity modulated by the stamp.
		coverage := max(0, min(1, foreground[3]*amount))
		remain := max(0, min(1, background[3])) * (1 - coverage)
		out[3] = coverage + remain
		if out[3] > 0 {
			for i := range 3 {
				out[i] = max(0, min(1, (coverage*foreground[i]+remain*background[i])/out[3]))
			}
		}
	} else {
		for i, c := range foreground {
			if mode == "multiply" {
				c *= background[i]
			}
			out[i] = matrix.Lerp(background[i], c, amount)
		}
	}
	return out
}
