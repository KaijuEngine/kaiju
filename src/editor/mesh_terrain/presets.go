package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ToolPreset is an ordered, named entry in the terrain's shared tool palette.
// Capture the complete editable input, including an alpha or cutter snapshot,
// without giving it any influence over the evaluated terrain.
type ToolPreset struct {
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Settings    Operation `json:"settings"`
}

func (d *Document) Preset(name string) (ToolPreset, bool) {
	for _, p := range d.Presets {
		if strings.EqualFold(name, p.Name) {
			p.Settings = p.Settings.CloneSettings()
			return p, true
		}
	}
	return ToolPreset{}, false
}

// PresetInput borrows only the immutable brush alpha, image or mesh.
// The receiving tool keeps its own settings, including transforms.
func (d *Document) PresetInput(name string, op Operation) (Operation, error) {
	p, ok := d.Preset(name)
	if !ok {
		return op, fmt.Errorf("unknown tool preset %q", name)
	}
	fields := ToolControls(op.Tool)
	switch {
	case p.Settings.Raster != nil && slices.Contains(fields, "raster"):
		op.Raster = p.Settings.Raster
	case p.Settings.Source != nil && slices.Contains(fields, "source"):
		op.Source = p.Settings.Source
	default:
		return op, fmt.Errorf("preset %q has no compatible input for %s", name, op.Tool)
	}
	return op, nil
}

func (c sourceChecks) checkPresets(presets []ToolPreset) error {
	if len(presets) > 256 {
		return errors.New("at most 256 terrain presets are supported")
	}
	for i, p := range presets {
		if strings.TrimSpace(p.Name) != p.Name || p.Name == "" || len(p.Name) > 128 || len(p.Description) > 1024 || strings.ContainsAny(p.Name, "\r\n\t") {
			return errors.New("supply a preset name up to 128 bytes and a description up to 1024 bytes")
		}
		for _, q := range presets[:i] {
			if strings.EqualFold(p.Name, q.Name) {
				return fmt.Errorf("preset %q already exists", p.Name)
			}
		}
		if p.Settings.Hidden {
			return errors.New("presets cannot set operation visibility")
		}
		if err := c.check(p.Settings); err != nil {
			return fmt.Errorf("preset %q: %w", p.Name, err)
		}
	}
	return nil
}

// EditPreset records a palette-only change. Geometry, foliage placement and
// active layer stay intact. Undo/redo restore the palette in document order.
func (s *Session) EditPreset(action, target string, entry ToolPreset) error {
	if s.Stroking() {
		return errors.New("finish the active stroke first")
	}
	list := slices.Clone(s.Doc.Presets)
	i := slices.IndexFunc(list, func(p ToolPreset) bool { return strings.EqualFold(target, p.Name) })
	if action != "add" && i < 0 {
		return fmt.Errorf("unknown tool preset %q", target)
	}
	switch action {
	case "add", "update":
		if action == "add" && target != "" {
			return errors.New("use update to overwrite a named preset")
		}
		entry.Name = strings.TrimSpace(entry.Name)
		entry.Settings.Hidden = false
		entry.Settings = s.captureOperation(entry.Settings)
		if action == "add" {
			list = append(list, entry)
		} else {
			list[i] = entry
		}
	case "delete":
		list = slices.Delete(list, i, i+1)
	case "up", "down":
		j := i - 1
		if action == "down" {
			j = i + 1
		}
		if j < 0 || j >= len(list) {
			return errors.New("preset is at the end of the palette")
		}
		list[i], list[j] = list[j], list[i]
	default:
		return errors.New("choose add, update, delete, up or down")
	}
	if err := (sourceChecks{}).checkPresets(list); err != nil {
		return err
	}
	before := s.current()
	s.Doc.Presets = list
	s.record(before)
	return nil
}
