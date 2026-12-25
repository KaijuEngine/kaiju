//go:build !surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"kaijuengine.com/rendering/gi/charts"
)

func (*surfaceGPU) fillReference([]charts.Placement, []*skySurface, charts.Layout, []byte) error {
	return errors.New("chart reference requires the surfacegi diagnostic build")
}
