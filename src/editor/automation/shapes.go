package automation

import (
	"bytes"
	"encoding/json"
	"errors"

	"kaijuengine.com/automation/shapequery"
	"kaijuengine.com/matrix"
)

func shapeOperation(b *batch, name string, a Args) (any, error) {
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	if name == "stage.query2d" {
		q, err := shapequery.Parse(raw, false)
		if err != nil {
			return nil, err
		}
		instances, err := b.doc.ShapeInstances()
		if err != nil {
			return nil, err
		}
		return shapequery.Matches(q.Run(instances)), nil
	}
	opts := struct {
		ID        string
		Threshold uint8
		Tolerance matrix.Float
	}{Threshold: 128, Tolerance: 1}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&opts); err != nil {
		return nil, err
	}
	if opts.ID == "" || opts.Threshold == 0 || opts.Tolerance < 0 {
		return nil, errors.New("expected sprite id, threshold 1-255 and non-negative pixel tolerance")
	}
	trace, err := b.doc.TraceShape(opts.ID, opts.Threshold, opts.Tolerance)
	if err != nil {
		return nil, err
	}
	return Args{"fields": Args{"Kind": "polygon", "Center": trace.Shape.Center, "Points": trace.Shape.Points}, "shape": trace.Shape, "islands": trace.Islands, "holes": trace.Holes}, nil
}
