package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// An imported alpha stamp can be shared by thousands of samples. Validate
// immutable input buffers only once during a full document replay.
type sourceChecks struct {
	rasters        map[*Raster]bool
	meshes         map[*Mesh]bool
	hiddenChannels map[string]bool
}

func checkOperation(op Operation) error {
	return sourceChecks{}.check(op)
}

// ValidateToolSettings checks inputs before installing a tool in the
// inspector. Its source or control points may still be incomplete.
func ValidateToolSettings(op Operation) error {
	if op.Tool == "inspect" || op.Tool == "foliage" {
		return nil
	}
	return checkOperation(op)
}

func (checked sourceChecks) check(op Operation) error {
	if toolGroup(op.Tool) == "" {
		return fmt.Errorf("unknown terrain tool %q", op.Tool)
	}
	for _, v := range []matrix.Vec3{op.Center, op.Normal, op.Size, op.Scale, op.Delta, op.Rotation} {
		if !validVector(v) {
			return errors.New("invalid tool transform")
		}
	}
	for _, p := range op.Points {
		if !validVector(p) {
			return errors.New("invalid point")
		}
	}
	for _, x := range []matrix.Float{op.Radius, op.Strength, op.Falloff, op.Value, op.Frequency, op.Brush.Snap, op.Brush.ErosionBias, op.Brush.SmoothingBlend} {
		if !validNumber(x) {
			return errors.New("invalid tool value")
		}
	}
	for _, x := range op.Color {
		if !validNumber(x) {
			return errors.New("invalid color")
		}
	}
	for _, v := range []*matrix.Vec3{op.Brush.PlaneOrigin, op.Brush.SphereCenter} {
		if v != nil && !validVector(*v) {
			return errors.New("invalid brush origin")
		}
	}
	if op.Brush.Slope != nil && !validNumber(*op.Brush.Slope) {
		return errors.New("invalid slope")
	}
	if op.Segments < 0 || op.Segments > MaxVertices || op.Iterations < 0 || op.Iterations > MaxVertices || op.Falloff < 0 || op.Falloff > 1 {
		return errors.New("invalid segments, iterations or falloff")
	}
	if r := op.Raster; r != nil && !checked.rasters[r] {
		if checkRasterSize(r.Width, r.Height) != nil || len(r.Values) != r.Width*r.Height {
			return errors.New("invalid raster dimensions")
		}
		for _, x := range r.Values {
			if !validNumber(x) {
				return errors.New("invalid raster value")
			}
		}
		if checked.rasters != nil {
			checked.rasters[r] = true
		}
	}
	if op.Source != nil && !checked.meshes[op.Source] {
		if len(op.Source.Positions) == 0 {
			return errors.New("empty source mesh")
		}
		if err := ValidateMesh(op.Source); err != nil {
			return fmt.Errorf("source: %w", err)
		}
		if checked.meshes != nil {
			checked.meshes[op.Source] = true
		}
	}
	return nil
}

// Evaluate regenerates the entire surface from immutable source data.
// Bound layer depth even for hidden branches before recursing through the tree.
func Evaluate(doc *Document) (Mesh, error) {
	if doc == nil || doc.Version != 1 || doc.ID == "" || strings.TrimSpace(doc.Name) == "" {
		return Mesh{}, errors.New("invalid mesh terrain document or version")
	}
	if err := ValidateMesh(&doc.Base); err != nil {
		return Mesh{}, fmt.Errorf("base: %w", err)
	}
	if err := ValidateFoliage(doc.Foliage); err != nil {
		return Mesh{}, err
	}
	if len(doc.Layers) == 0 {
		return Mesh{}, errors.New("terrain needs at least one layer")
	}
	m := doc.Base.Clone()
	m.RecalculateNormals()
	checks := sourceChecks{make(map[*Raster]bool), make(map[*Mesh]bool), make(map[string]bool)}
	if err := checks.evaluateLayers(&m, doc.Layers, 0, true); err != nil {
		return Mesh{}, err
	}
	return m, nil
}

// A disabled writer contributes zero to a downstream mask. Keep earlier
// contributions intact and continue to reject misspelled channel names.
func (checked sourceChecks) maskInput(m *Mesh, name string) error {
	if name == "" || !checked.hiddenChannels[name] {
		return nil
	}
	if _, exists := m.Weights[name]; exists {
		return nil
	}
	if len(m.Weights) >= 128 {
		return errors.New("too many weight channels")
	}
	if m.Weights == nil {
		m.Weights = make(map[string][]matrix.Float)
	}
	m.Weights[name] = make([]matrix.Float, len(m.Positions))
	return nil
}

func (checked sourceChecks) recordHidden(op Operation) {
	switch op.Tool {
	case "attribute":
		switch op.Brush.Action {
		case "copy", "rename":
			checked.hiddenChannels[op.Brush.Name] = true
		case "", "add", "fill", "height", "slope":
			checked.hiddenChannels[op.Channel] = true
		}
	case "paint", "paintErase", "texture", "spline", "patch", "noise", "brush", "mesh":
		checked.hiddenChannels[op.Channel] = true
	case "convert", "merge", "stitch", "duplicate", "pattern":
		if op.Source != nil {
			for key := range op.Source.Weights {
				checked.hiddenChannels[key] = true
			}
		}
	}
}

func (checked sourceChecks) evaluateLayers(m *Mesh, layers []Layer, depth int, visible bool) error {
	if depth > 32 {
		return errors.New("too many nested terrain layers")
	}
	for i := range layers {
		layer := &layers[i]
		if strings.TrimSpace(layer.Name) == "" || !validNumber(layer.Opacity) || layer.Opacity < 0 || layer.Opacity > 1 {
			return errors.New("layers require a name and opacity in [0,1]")
		}
		active := visible && !layer.Hidden && layer.Opacity != 0
		if active {
			if err := checked.maskInput(m, layer.Mask); err != nil {
				return err
			}
		}
		var before Mesh
		// Only layers that restore or interpolate their input need a copy.
		switch layer.Blend {
		case "", "normal", "raise", "lower":
		default:
			return fmt.Errorf("unknown layer blend %q", layer.Blend)
		}
		blend := layer.blends()
		if active && (blend || slices.ContainsFunc(layer.Operations, needsLayerInput)) {
			before = m.Clone()
		}
		for j, op := range layer.Operations {
			err := checked.check(op)
			if err == nil && (!active || op.Hidden) {
				checked.recordHidden(op)
				continue
			}
			if err == nil {
				err = checked.maskInput(m, op.Mask)
			}
			if err == nil && (op.Tool == "paintSmooth" || op.Tool == "paint" && op.Mode == "smooth" || op.Tool == "attribute" && op.Brush.Action != "add") {
				err = checked.maskInput(m, op.Channel)
			}
			if err == nil {
				err = applyOperation(m, &before, op)
			}
			if err != nil {
				return fmt.Errorf("%s / %s %d: %w", layer.Name, op.Tool, j+1, err)
			}
		}
		if err := checked.evaluateLayers(m, layer.Children, depth+1, active); err != nil {
			return err
		}
		if active && blend {
			if err := blendLayer(m, &before, layer); err != nil {
				return fmt.Errorf("%s: %w", layer.Name, err)
			}
			m.RecalculateNormals()
		}
	}
	return nil
}

func needsLayerInput(op Operation) bool {
	return op.Tool == "erase" || op.Tool == "paintErase" || op.Tool == "sculptMax" ||
		(op.Strength < 0 && (op.Tool == "paint" || op.Tool == "vertexPaint"))
}

func applyOperation(m, base *Mesh, op Operation) error {
	var err error
	group := toolGroup(op.Tool)
	switch group {
	case "Sculpt", "Paint":
		err = applyBrush(m, base, op)
	case "Modifiers":
		err = applyModifier(m, op)
	default:
		err = applyGeometry(m, op)
	}
	if err != nil {
		return err
	}
	// A topology edit can invalidate the normal buffer. Normals are derived.
	if group != "Paint" && group != "Sculpt" {
		m.Normals = nil
	}
	if err = ValidateMesh(m); err != nil {
		return err
	}
	if group != "Paint" {
		m.RecalculateNormals()
	}
	return nil
}

// Interpolate against the input to the layer, never against a previous
// preview. Missing paint channels start at zero, vertex tint starts at white.
func blendLayer(m, base *Mesh, l *Layer) error {
	if len(m.Positions) != len(base.Positions) || !slices.Equal(m.Indices, base.Indices) || !slices.Equal(m.Sections, base.Sections) {
		return errors.New("topology changes need an unmasked layer at full opacity")
	}
	mask := base.Weights[l.Mask]
	if l.Mask != "" && mask == nil {
		return fmt.Errorf("missing input mask %q", l.Mask)
	}
	if m.Weights == nil {
		m.Weights = make(map[string][]matrix.Float)
	}
	for key := range base.Weights {
		if _, ok := m.Weights[key]; !ok {
			// A partially blended rename retains both old and new channels.
			if len(m.Weights) >= 128 {
				return errors.New("too many weight channels after blending")
			}
			m.Weights[key] = make([]matrix.Float, len(m.Positions))
		}
	}
	for i, p := range m.Positions {
		alpha := l.Opacity
		if mask != nil {
			w := matrix.Clamp(mask[i], 0, 1)
			if l.InvertMask {
				w = 1 - w
			}
			alpha *= w
		}
		switch l.Blend {
		case "raise":
			p[1] = max(p.Y(), base.Positions[i].Y())
		case "lower":
			p[1] = min(p.Y(), base.Positions[i].Y())
		}
		m.Positions[i] = matrix.Vec3Lerp(base.Positions[i], p, alpha)
		if len(m.Colors) != 0 {
			c := matrix.ColorWhite()
			if len(base.Colors) != 0 {
				c = base.Colors[i]
			}
			for j, v := range m.Colors[i] {
				m.Colors[i][j] = c[j] + float32(alpha)*(v-c[j])
			}
		}
		for name, values := range m.Weights {
			var start matrix.Float
			if old := base.Weights[name]; old != nil {
				start = old[i]
			}
			values[i] = matrix.Lerp(start, values[i], alpha)
		}
	}
	return nil
}
