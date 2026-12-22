package project

import (
	"encoding/json"
	"fmt"
	"os"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/display"
)

// PreviewSelection is editor session state and never part of the game archive.
type PreviewSelection struct {
	Shared, Stage, UI string
}

func (s *Settings) ValidateDisplay() error {
	if _, err := s.Display.Parse(); err != nil {
		return err
	}
	_, err := display.Presets(s.PreviewPresets)
	return err
}

func (s Settings) previewRatio(name string) (display.Size, error) {
	if name == "" {
		return s.Display.DefaultRatio(), nil
	}
	presets, err := display.Presets(s.PreviewPresets)
	if err != nil {
		return display.Size{}, err
	}
	for _, p := range presets {
		if p.Name == name {
			return p.Ratio, nil
		}
	}
	return display.Size{}, fmt.Errorf("unknown preview preset %q", name)
}

func (s Settings) PreviewSize(name string, w, h int) (int, int, error) {
	ratio, err := s.previewRatio(name)
	if err != nil {
		return 0, 0, err
	}
	w, h = display.Preview(ratio, w, h)
	return w, h, nil
}

func (p *Project) NextPreview(name string) string {
	presets, _ := display.Presets(p.Settings.PreviewPresets)
	if len(presets) == 0 {
		return ""
	}
	if name == "" {
		return presets[0].Name
	}
	for i, preset := range presets {
		if preset.Name == name && i+1 < len(presets) {
			return presets[i+1].Name
		}
	}
	return ""
}

// PreviewRatio resolves the authored ratio before rounding the target to whole pixels.
func (p *Project) PreviewRatio(local *string) display.Size {
	for _, choice := range []*string{local, &p.Preview.Shared} {
		if *choice != "" {
			if ratio, err := p.Settings.previewRatio(*choice); err == nil {
				return ratio
			}
			*choice = ""
		}
	}
	return p.Settings.Display.DefaultRatio()
}

func (p *Project) PreviewSize(local *string) (int, int) {
	ratio := p.PreviewRatio(local)
	if !ratio.Valid() {
		return 0, 0
	}
	return display.Preview(ratio, 1280, 720)
}

// SavedPreview uses project defaults for repeatable headless runs.
func SavedPreview(root *os.Root, name string, w, h int) (int, int, error) {
	var s Settings
	if root != nil {
		raw, err := root.ReadFile(pfs.ProjectConfigFile)
		if err == nil {
			if err = json.Unmarshal(raw, &s); err != nil {
				return 0, 0, err
			}
		} else if !os.IsNotExist(err) {
			return 0, 0, err
		}
	}
	return s.PreviewSize(name, w, h)
}
