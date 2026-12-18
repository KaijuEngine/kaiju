package automation

import (
	"bytes"
	"encoding/json"

	"kaijuengine.com/editor/authoring"
)

func compositionOperation(b *batch, name string, a Args) (any, error) {
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	switch name {
	case "stage.arrange":
		var o struct {
			IDs       []string
			Operation string
		}
		if err = dec.Decode(&o); err != nil {
			return nil, err
		}
		return b.doc.Arrange(o.IDs, o.Operation)
	case "stage.snap":
		var o authoring.SnapOptions
		if err = dec.Decode(&o); err != nil {
			return nil, err
		}
		return b.doc.Snap(o)
	}
	var o struct {
		Camera        string
		Width, Height int
	}
	if err = dec.Decode(&o); err != nil {
		return nil, err
	}
	if name == "stage.draw_order" {
		return b.doc.DrawOrder(o.Camera, o.Width, o.Height)
	}
	return b.doc.Framing(o.Camera, o.Width, o.Height)
}
