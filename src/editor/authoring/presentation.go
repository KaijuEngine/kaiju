package authoring

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/sequence"
	"kaijuengine.com/engine/ui/kui"
	stageui "kaijuengine.com/engine_entity_data/engine_entity_data_ui"
)

func (d *Document) Presentation(b stages.EntityDataBinding) (*kui.Result, error) {
	cfg, err := componentSettings[stageui.UIDocumentEntityData](d, b, "ui")
	if err != nil {
		return nil, err
	}
	data, err := cfg.Properties()
	if err != nil {
		return nil, err
	}
	studio, err := OpenStudio(d, string(cfg.Document))
	if err != nil {
		return nil, err
	}
	return studio.Compile(d, data)
}

// PresentationProperties describes the concrete document after property,
// component, repeat and conditional expansion, without executing its actions.
func PresentationProperties(result *kui.Result) []string {
	root, err := html.Parse(strings.NewReader(result.HTML))
	if err != nil {
		return nil
	}
	var props []string
	for node := range root.Descendants() {
		if node.Type != html.ElementNode {
			continue
		}
		for _, attr := range node.Attr {
			if attr.Key != "id" {
				continue
			}
			prefix := "ui." + attr.Val + "."
			if id, _ := sequence.UI(prefix + "opacity"); id == "" {
				continue
			}
			props = append(props, prefix+"opacity")
			frames := 0
			for c := range node.ChildNodes() {
				if c.Type == html.ElementNode {
					frames++
				}
			}
			if frames > 1 {
				props = append(props, prefix+"portrait")
			}
			for c := range node.Descendants() {
				if c.Type == html.TextNode && strings.TrimSpace(c.Data) != "" {
					props = append(props, prefix+"reveal")
					break
				}
			}
		}
	}
	return props
}

func (d *Document) checkUITrack(b stages.EntityDataBinding, property string) error {
	c, err := d.Presentation(b)
	if err != nil {
		return err
	}
	if !slices.Contains(PresentationProperties(c), property) {
		return fmt.Errorf("screen has no compatible element for %s", property)
	}
	return nil
}
