package stage_workspace

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/ui"
)

// Local editor preferences are scoped to the project and the stable Sprite
// content ID. Never derive a filesystem path from a user-provided preset name.
const brushFile = ".kaiju/tile-brushes.json"

type brushLibrary map[string]map[string]authoring.TileEdit

func readBrushes(fs *pfs.FileSystem) (brushLibrary, error) {
	lib := brushLibrary{}
	raw, err := fs.ReadFile(brushFile)
	if errors.Is(err, os.ErrNotExist) {
		return lib, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &lib); err != nil || lib == nil {
		return nil, errors.New("cannot read saved brushes")
	}
	return lib, nil
}

func writeBrush(fs *pfs.FileSystem, sheet, name string, brush *authoring.TileEdit) error {
	if strings.TrimSpace(name) == "" || len(name) > 96 {
		return errors.New("enter a brush name up to 96 bytes")
	}
	fs.Lock(brushFile)
	defer fs.Unlock(brushFile)
	lib, err := readBrushes(fs)
	if err != nil {
		return err
	}
	if lib[sheet] == nil {
		lib[sheet] = map[string]authoring.TileEdit{}
	}
	if brush == nil {
		delete(lib[sheet], name)
	} else {
		lib[sheet][name] = *brush
	}
	data, err := json.MarshalIndent(lib, "", "  ")
	if err != nil {
		return err
	}
	if err = fs.MkdirAll(".kaiju", 0755); err != nil {
		return err
	}
	tmp := brushFile + "." + rand.Text() + ".tmp"
	defer fs.Remove(tmp)
	if err = fs.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return fs.Rename(tmp, brushFile)
}

func (t *tilePainter) showTools(id string) {
	for _, row := range []string{"tileMain", "tileAdvanced", "tileOptions"} {
		t.w.contentUI.element(row).UI.SetVisibility(id == row)
	}
}
func (t *tilePainter) setupBrushOptions() {
	t.showTools("tileMain")
	t.setBrushValues()
	t.reloadPresets("")
}
func (t *tilePainter) setBrushValues() {
	c := &t.w.contentUI
	b := t.state.brush
	density := b.Density
	if density == 0 {
		density = 50
	}
	c.element("tileSeed").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(b.Seed))
	c.element("tileDensity").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(density))
	opts := []ui.SelectOption{{Name: "Palette sprites"}}
	for _, cc := range t.w.ed.Cache().List() {
		if strings.EqualFold(cc.Config.Type, "Template") {
			opts = append(opts, ui.SelectOption{Name: cc.Config.Name, Value: cc.Id()})
		}
	}
	reloadSpriteOptions(c.element("tileSource").UI.ToSelect(), opts, b.Template)
}
func (t *tilePainter) reloadPresets(name string) {
	lib, err := readBrushes(t.w.ed.ProjectFileSystem())
	if err != nil {
		t.status(err.Error())
		return
	}
	opts := []ui.SelectOption{{Name: "Brush presets"}}
	for _, key := range slices.Sorted(maps.Keys(lib[string(t.layer.Tileset)])) {
		opts = append(opts, ui.SelectOption{Name: key, Value: key})
	}
	c := &t.w.contentUI
	reloadSpriteOptions(c.element("tileSaved").UI.ToSelect(), opts, name)
	c.element("tileName").UI.ToInput().SetTextWithoutEvent(name)
}
func (t *tilePainter) readBrushValues() error {
	c := &t.w.contentUI
	seed, err := strconv.Atoi(strings.TrimSpace(c.element("tileSeed").UI.ToInput().Text()))
	if err != nil {
		return errors.New("seed must be an integer")
	}
	density, err := strconv.Atoi(strings.TrimSpace(c.element("tileDensity").UI.ToInput().Text()))
	if err != nil || density < 1 || density > 100 {
		return errors.New("density must be 1 to 100")
	}
	b := &t.state.brush
	b.Seed, b.Density, b.Template = seed, density, c.element("tileSource").UI.ToSelect().Value()
	return nil
}

func (t *tilePainter) preset(action string) error {
	fs := t.w.ed.ProjectFileSystem()
	c := &t.w.contentUI
	sheet := string(t.layer.Tileset)
	key := c.element("tileSaved").UI.ToSelect().Value()
	if action == "save" {
		if err := t.readBrushValues(); err != nil {
			return err
		}
		b := t.state.brush
		switch b.Tool {
		case "brush", "line", "ellipse", "pattern", "scatter", "terrain", "entity", "rectangle":
		default:
			b.Tool = "brush"
		}
		key = strings.TrimSpace(c.element("tileName").UI.ToInput().Text())
		if err := writeBrush(fs, sheet, key, &b); err != nil {
			return err
		}
		t.reloadPresets(key)
		t.status("Saved " + key)
		return nil
	}
	if key == "" {
		return errors.New("choose a saved brush")
	}
	if action == "forget" {
		if err := writeBrush(fs, sheet, key, nil); err != nil {
			return err
		}
		t.reloadPresets("")
		t.status("Deleted " + key)
		return nil
	}
	lib, err := readBrushes(fs)
	if err != nil {
		return err
	}
	b, ok := lib[sheet][key]
	if !ok || !validStamp(t.doc, b) {
		return fmt.Errorf("check the tiles and orientation in %q", key)
	}
	switch b.Tool {
	case "brush", "line", "ellipse", "pattern", "scatter", "terrain", "entity", "rectangle":
	default:
		return errors.New("unsupported saved brush")
	}
	// A preset cannot inject an in-progress gesture or a destination.
	b = authoring.TileEdit{Tool: b.Tool, Stamp: b.Stamp, Rotation: b.Rotation, FlipX: b.FlipX, FlipY: b.FlipY, Seed: b.Seed, Density: b.Density, Template: b.Template}
	t.state.brush = b
	t.setBrushValues()
	t.reloadPresets(key)
	t.showTools("tileMain")
	t.syncPalette()
	return nil
}

func (t *tilePainter) optionAction(action string) bool {
	switch action {
	case "more":
		t.showTools("tileAdvanced")
	case "settings":
		t.showTools("tileOptions")
	case "back", "closesettings":
		if action == "closesettings" {
			if err := t.readBrushValues(); err != nil {
				t.status(err.Error())
				return true
			}
		}
		t.showTools("tileMain")
	case "load", "save", "forget":
		if err := t.preset(action); err != nil {
			t.status(err.Error())
		}
	case "chunks":
		t.toggleChunks()
	case "solo":
		t.toggleSolo()
	default:
		return false
	}
	return true
}
