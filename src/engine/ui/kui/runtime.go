package kui

import (
	"fmt"
	"strings"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

// Load reads a .kui asset using the game's normal asset database. All action
// names and texture dependencies are checked before any controls are allocated.
func Load(manager *ui.Manager, id string, data map[string]any, actions map[string]func(*document.Element)) (*document.Document, error) {
	return load(manager, id, data, actions, nil)
}

// LoadWithHandler routes declared KUI action names to one owner. The owner
// supplies behavior and can route events to the game's component or controller.
func LoadWithHandler(manager *ui.Manager, id string, data map[string]any, handle func(string, *document.Element)) (*document.Document, error) {
	return load(manager, id, data, nil, handle)
}

func load(manager *ui.Manager, id string, data map[string]any, actions map[string]func(*document.Element), handle func(string, *document.Element)) (*document.Document, error) {
	db := manager.Host.AssetDatabase()
	source, err := db.ReadText(id)
	if err != nil {
		return nil, err
	}
	r, err := Compile(source, data, db.ReadText)
	if err != nil {
		return nil, fmt.Errorf("load %q: %w", id, err)
	}
	if handle != nil {
		actions = make(map[string]func(*document.Element), len(r.Actions))
		for _, name := range r.Actions {
			actions[name] = func(e *document.Element) { handle(name, e) }
		}
	}
	if err = r.ValidateActions(actions); err != nil {
		return nil, err
	}
	for _, asset := range r.Assets {
		imageID, region, tagged := strings.Cut(asset, "#")
		if !db.Exists(imageID) {
			return nil, fmt.Errorf("missing KUI image %q", asset)
		}
		if tagged {
			raw, err := db.Read(imageID)
			if err != nil {
				return nil, err
			}
			doc, err := visual2d.DecodeSprite(raw, imageID)
			if err != nil {
				return nil, fmt.Errorf("KUI sprite %q: %w", asset, err)
			}
			if _, ok := doc.Region(region); !ok || !db.Exists(doc.Texture) {
				return nil, fmt.Errorf("missing KUI sprite region or texture for %q", asset)
			}
		}
	}
	if build.Ai_driver {
		return loadInstrumented(manager, id, r, actions), nil
	}
	return markup.DocumentFromHTMLStringStandard(manager, r.HTML, "", "", nil, actions, nil), nil
}

// ValidateActions checks the entire component graph, including hidden branches.
func (r *Result) ValidateActions(actions map[string]func(*document.Element)) error {
	for _, name := range r.Actions {
		if actions[name] == nil {
			return fmt.Errorf("missing Go handler for KUI action %q", name)
		}
	}
	return nil
}
