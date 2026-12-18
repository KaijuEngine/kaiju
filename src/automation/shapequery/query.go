// Package shapequery gives Stage and the game driver identical spatial query
// inputs. Neither path needs a physics world or advances the simulation.
package shapequery

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/matrix"
)

type Query struct {
	Point, Min, Max, From, To []matrix.Float
	Pointer                   bool
	Tolerance                 matrix.Float
}

func Parse(raw []byte, live bool) (Query, error) {
	var q Query
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return q, err
	}
	for _, v := range [][]matrix.Float{q.Point, q.Min, q.Max, q.From, q.To} {
		if v != nil && len(v) != 2 {
			return q, errors.New("expected two coordinates per point")
		}
	}
	if q.Tolerance < 0 {
		return q, errors.New("tolerance must be non-negative")
	}
	n := 0
	if q.Pointer {
		if !live {
			return q, errors.New("pointer requires a game window")
		}
		n++
	}
	if q.Point != nil {
		n++
	}
	if q.Min != nil || q.Max != nil {
		if q.Min == nil || q.Max == nil || q.Min[0] > q.Max[0] || q.Min[1] > q.Max[1] {
			return q, errors.New("provide ordered min and max corners")
		}
		n++
	}
	if q.From != nil || q.To != nil {
		if q.From == nil || q.To == nil || matrix.Vec2(q.From) == matrix.Vec2(q.To) {
			return q, errors.New("provide distinct from and to points")
		}
		n++
	}
	if n != 1 {
		return q, fmt.Errorf("expected one spatial query, got %d", n)
	}
	if q.Tolerance != 0 && q.Point == nil && !q.Pointer {
		return q, errors.New("tolerance is only supported on point and pointer tests")
	}
	return q, nil
}

func (q Query) Run(instances []shape2d.Instance) []shape2d.Hit {
	switch {
	case q.Point != nil:
		return shape2d.Point(instances, matrix.Vec2(q.Point), q.Tolerance)
	case q.Min != nil:
		return shape2d.Overlap(instances, matrix.Vec2(q.Min), matrix.Vec2(q.Max))
	case q.From != nil:
		return shape2d.Raycast(instances, matrix.Vec2(q.From), matrix.Vec2(q.To))
	}
	return nil
}

type Result struct {
	Count int           `json:"count"`
	Hits  []shape2d.Hit `json:"hits"`
}

func Matches(hits []shape2d.Hit) Result {
	if hits == nil {
		hits = []shape2d.Hit{}
	}
	return Result{len(hits), hits}
}
