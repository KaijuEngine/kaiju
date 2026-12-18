package automation

import (
	"bytes"
	"encoding/json"
	"errors"

	"kaijuengine.com/automation/shapequery"
	"kaijuengine.com/matrix"
)

func light2DOperation(b *batch, _ string, a Args) (any, error) {
	var q struct {
		Point, Normal []matrix.Float
		Layer         int32
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return nil, err
	}
	if len(q.Point) != 2 || q.Normal != nil && len(q.Normal) != 3 {
		return nil, errors.New("expected a world XY point and optional XYZ normal")
	}
	normal := matrix.Vec3{0, 0, 1}
	if q.Normal != nil {
		normal = matrix.Vec3(q.Normal)
	}
	rows, err := b.doc.LightContributions(matrix.Vec2(q.Point), q.Layer, normal)
	if err != nil {
		return nil, err
	}
	color := matrix.Vec3{}
	matched := false
	for _, r := range rows {
		if !r.Filtered {
			matched = true
			color.AddAssign(r.Color)
		}
	}
	if !matched {
		color = matrix.Vec3One()
	}
	return Args{"color": color, "count": len(rows), "lights": rows}, nil
}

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
