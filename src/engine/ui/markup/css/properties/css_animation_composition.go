package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p AnimationComposition) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	return style.ValidateMotion(p.Key(), values)
}
