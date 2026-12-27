package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/matrix"
)

// InputEdit uses the one-based vertex, face and row-major sample numbers
// shown by the inspector. Section and normal group IDs retain their values.
type InputEdit struct {
	Kind        string        `json:"kind"`
	Index       int           `json:"index,omitempty"`
	Position    *matrix.Vec3  `json:"position,omitempty"`
	Normal      *matrix.Vec3  `json:"normal,omitempty"`
	NormalGroup *uint32       `json:"normalGroup,omitempty"`
	UV          *matrix.Vec2  `json:"uv,omitempty"`
	Color       *matrix.Color `json:"color,omitempty"`
	Channel     string        `json:"channel,omitempty"`
	Value       *matrix.Float `json:"value,omitempty"`
	Pivot       *matrix.Vec3  `json:"pivot,omitempty"`
	Corners     *[3]int       `json:"corners,omitempty"`
	Section     *int          `json:"section,omitempty"`
}

// EditOperationInputs applies ordered edits atomically. Clone each affected
// snapshot once, even if a patch changes many vertices or image samples.
func EditOperationInputs(op Operation, edits []InputEdit) (Operation, error) {
	if len(edits) == 0 {
		return op, errors.New("provide at least one input edit")
	}
	next := op
	for i, edit := range edits {
		if edit.Kind == "sample" {
			r := next.Raster
			if r == nil || checkRasterSize(r.Width, r.Height) != nil || len(r.Values) != r.Width*r.Height ||
				edit.Index < 1 || edit.Index > len(r.Values) || edit.Value == nil && edit.Color == nil || edit.Value != nil && !validNumber(*edit.Value) ||
				len(r.Colors) > 0 && len(r.Colors) != len(r.Values) || edit != (InputEdit{Kind: "sample", Index: edit.Index, Value: edit.Value, Color: edit.Color}) {
				return op, fmt.Errorf("input edit %d needs a valid raster sample index and value or RGBA color", i+1)
			}
			if r == op.Raster {
				next.Raster = copyRaster(r)
			}
			if edit.Color != nil {
				for _, v := range *edit.Color {
					if !validNumber(v) {
						return op, fmt.Errorf("input edit %d needs finite RGBA components", i+1)
					}
				}
				if len(next.Raster.Colors) == 0 {
					colors := make([]matrix.Color, len(r.Values))
					for j := range colors {
						colors[j] = r.Pixel(j)
					}
					next.Raster.Colors = colors
				}
				next.Raster.Colors[edit.Index-1] = *edit.Color
			}
			if edit.Value != nil {
				next.Raster.Values[edit.Index-1] = *edit.Value
			}
			continue
		}
		if next.Source == op.Source {
			if err := ValidateMesh(op.Source); err != nil {
				return op, fmt.Errorf("input edit %d: %w", i+1, err)
			}
			next.Source = copyMesh(op.Source)
		}
		if err := edit.apply(next.Source); err != nil {
			return op, fmt.Errorf("input edit %d: %w", i+1, err)
		}
	}
	if next.Source != op.Source {
		if len(next.Source.Indices) == 0 {
			return op, errors.New("keep at least one source triangle")
		}
		if err := ValidateMesh(next.Source); err != nil {
			return op, err
		}
	}
	return next, nil
}

func (e InputEdit) apply(m *Mesh) error {
	n := len(m.Positions)
	switch e.Kind {
	case "vertex", "duplicateVertex", "removeVertex":
		if e.Index < 1 || e.Index > n {
			return errors.New("vertex index out of range")
		}
	case "face", "removeFace":
		if e.Index < 1 || e.Index > len(m.Indices)/3 {
			return errors.New("face index out of range")
		}
	default:
		if e.Index != 0 {
			return fmt.Errorf("%s does not take an index", e.Kind)
		}
	}
	i := e.Index - 1
	// Reject extraneous fields instead of ignoring part of a request.
	used := InputEdit{Kind: e.Kind, Index: e.Index}
	switch e.Kind {
	case "vertex":
		used.Position, used.Normal, used.NormalGroup = e.Position, e.Normal, e.NormalGroup
		used.UV, used.Color, used.Channel, used.Value = e.UV, e.Color, e.Channel, e.Value
		if used == (InputEdit{Kind: e.Kind, Index: e.Index}) {
			return errors.New("provide vertex properties")
		}
		if e.Position != nil {
			m.Positions[i] = *e.Position
		}
		if e.Normal != nil {
			if len(m.Normals) == 0 {
				m.RecalculateNormals()
			}
			m.Normals[i] = *e.Normal
		}
		if e.NormalGroup != nil {
			if len(m.NormalGroups) == 0 {
				m.NormalGroups = make([]uint32, n)
			}
			m.NormalGroups[i] = *e.NormalGroup
		}
		if e.UV != nil {
			if len(m.UVs) == 0 {
				m.UVs = make([]matrix.Vec2, n)
				// Match the preview and publisher's default planar mapping.
				for j, p := range m.Positions {
					m.UVs[j] = p.XZ()
				}
			}
			m.UVs[i] = *e.UV
		}
		if e.Color != nil {
			if len(m.Colors) == 0 {
				m.Colors = make([]matrix.Color, n)
				for j := range m.Colors {
					m.Colors[j] = matrix.ColorWhite()
				}
			}
			m.Colors[i] = *e.Color
		}
		if e.Channel != "" || e.Value != nil {
			if e.Value == nil || m.Weights[e.Channel] == nil {
				return errors.New("provide an existing channel and weight value")
			}
			m.Weights[e.Channel][i] = *e.Value
		}
	case "duplicateVertex", "removeVertex":
		if e.Kind == "duplicateVertex" {
			if n >= MaxVertices {
				return errors.New("too many vertices")
			}
		} else {
			for j, v := range m.Indices {
				if int(v) == i {
					return errors.New("remove only unused vertices")
				}
				if int(v) > i {
					m.Indices[j]--
				}
			}
		}
		remove := e.Kind == "removeVertex"
		m.Positions = editVertexCount(m.Positions, i, remove)
		m.Normals = editVertexCount(m.Normals, i, remove)
		m.NormalGroups = editVertexCount(m.NormalGroups, i, remove)
		m.UVs = editVertexCount(m.UVs, i, remove)
		m.Colors = editVertexCount(m.Colors, i, remove)
		for name, values := range m.Weights {
			m.Weights[name] = editVertexCount(values, i, remove)
		}
	case "face", "addFace":
		used.Corners, used.Section = e.Corners, e.Section
		if e.Kind == "addFace" {
			if e.Corners == nil || len(m.Indices)/3 >= MaxTriangles {
				return errors.New("provide three corners within the face limit")
			}
			i = len(m.Indices) / 3
			m.Indices = append(m.Indices, 0, 0, 0)
			if len(m.Sections) > 0 {
				m.Sections = append(m.Sections, 0)
			}
		}
		if e.Corners == nil && e.Section == nil {
			return errors.New("provide face corners or section")
		}
		if e.Corners != nil {
			for j, v := range e.Corners {
				if v < 1 || v > n || v == e.Corners[(j+1)%3] {
					return errors.New("provide three distinct one-based vertex numbers")
				}
				m.Indices[3*i+j] = uint32(v - 1)
			}
		}
		if e.Section != nil {
			if len(m.Sections) == 0 {
				m.Sections = make([]int, len(m.Indices)/3)
			}
			m.Sections[i] = *e.Section
		}
	case "removeFace":
		m.Indices = slices.Delete(m.Indices, 3*i, 3*i+3)
		if len(m.Sections) > 0 {
			m.Sections = slices.Delete(m.Sections, i, i+1)
		}
	case "pivot":
		used.Pivot = e.Pivot
		if e.Pivot == nil {
			return errors.New("provide a pivot")
		}
		m.Pivot = *e.Pivot
	case "addChannel", "removeChannel":
		used.Channel = e.Channel
		if strings.TrimSpace(e.Channel) == "" {
			return errors.New("provide a channel name")
		}
		_, exists := m.Weights[e.Channel]
		if e.Kind == "addChannel" {
			if exists || len(m.Weights) >= 128 {
				return errors.New("choose a new channel within the 128-channel limit")
			}
			m.Weights[e.Channel] = make([]matrix.Float, n)
		} else {
			if !exists {
				return fmt.Errorf("unknown weight channel %q", e.Channel)
			}
			delete(m.Weights, e.Channel)
		}
	case "recalculateNormals":
		m.RecalculateNormals()
	default:
		return fmt.Errorf("unknown input edit %q", e.Kind)
	}
	if used != e {
		return fmt.Errorf("unexpected properties for %s", e.Kind)
	}
	return nil
}

func editVertexCount[T any](values []T, i int, remove bool) []T {
	if len(values) == 0 {
		return values
	}
	if remove {
		return slices.Delete(values, i, i+1)
	}
	return append(values, values[i])
}
