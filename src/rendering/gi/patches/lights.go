// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"errors"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

const (
	LightOffset = 24
	LightWords  = 1 + 20*16
)

// Keep the primary directional light in push constants. Local lights
// occupy a reserved part of the cache, updated by the graphics queue.
type Lighting struct {
	Sun   [8]uint32
	Local [LightWords]uint32
}

func Lights(sources []incident.Source) (Lighting, error) {
	var l Lighting
	directional := false
	for _, s := range sources {
		for _, x := range s.Radiance {
			if !(x >= 0 && x <= 65504) {
				return l, errors.New("invalid patch light radiance")
			}
		}
		if s.Kind == incident.DirectionalSource {
			if directional || !(s.Direction.LengthSquared() > 0) || s.Direction.IsInf(0) {
				return l, errors.New("expected one valid patch sun")
			}
			directional = true
			l.Sun = Sun(s.Direction.Normal().Negative(), s.Radiance)
			continue
		}
		if s.Kind != incident.PointSource && s.Kind != incident.SpotSource {
			return l, errors.New("unknown patch light type")
		}
		at := 1 + int(l.Local[0])*16
		if at+16 > len(l.Local) {
			return l, errors.New("patch light capacity exceeded")
		}
		for _, x := range []matrix.Float{s.Constant, s.Linear, s.Quadratic, s.ClusterRange, s.Cutoff, s.OuterCutoff, s.Position[0], s.Position[1], s.Position[2]} {
			if !(matrix.Abs(x) <= matrix.FloatMax) {
				return l, errors.New("nonfinite patch light data")
			}
		}
		l.Local[0]++
		d := l.Local[at : at+16]
		put(d, s.Position)
		d[3] = bits(s.ClusterRange)
		put(d[4:], s.Radiance)
		d[7], d[8], d[9] = bits(s.Constant), bits(s.Linear), bits(s.Quadratic)
		if s.Kind == incident.SpotSource {
			if !(s.Direction.LengthSquared() > 0) || s.Direction.IsInf(0) {
				return l, errors.New("invalid patch spotlight")
			}
			d[10] = 1
			put(d[11:], s.Direction.Normal())
			d[14], d[15] = bits(s.Cutoff), bits(s.OuterCutoff)
		}
	}
	return l, nil
}
