package properties

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

type Appearance struct{ PropertyBase }

func (Appearance) Key() string { return "appearance" }
func (Appearance) Process(p *ui.Panel, _ *document.Element, v style.Values, _ *engine.Host) error {
	if len(v) != 1 {
		return fmt.Errorf("appearance requires one keyword")
	}
	switch v[0].Str {
	case "none":
		p.SetNativeAppearance(false)
	case "auto", "initial", "button", "textfield", "menulist", "listbox":
		p.SetNativeAppearance(true)
	default:
		return fmt.Errorf("unsupported appearance %q", v[0].Str)
	}
	return nil
}
func (Appearance) Reset(p *ui.Panel, _ *document.Element, _ *engine.Host) error {
	p.SetNativeAppearance(true)
	return nil
}

type ClipPath struct{ PropertyBase }

func (ClipPath) Key() string { return "clip-path" }
func (ClipPath) Process(p *ui.Panel, _ *document.Element, v style.Values, _ *engine.Host) error {
	if len(v) != 1 {
		return fmt.Errorf("clip-path requires a shape")
	}
	if v[0].Str == "none" {
		p.SetPaintClipEmpty(false)
		return nil
	}
	if v[0].Str == "inset" && len(v[0].Children) == 1 && v[0].Children[0].Unit == "%" && v[0].Children[0].Num == 50 {
		p.SetPaintClipEmpty(true)
		return nil
	}
	return fmt.Errorf("unsupported clip-path shape")
}
func (ClipPath) Reset(p *ui.Panel, _ *document.Element, _ *engine.Host) error {
	p.SetPaintClipEmpty(false)
	return nil
}
func init() {
	for _, key := range []string{"appearance", "-webkit-appearance", "-moz-appearance"} {
		PropertyMap[key] = Appearance{}
	}
	for _, key := range []string{"clip-path", "-webkit-clip-path"} {
		PropertyMap[key] = ClipPath{}
	}
}
