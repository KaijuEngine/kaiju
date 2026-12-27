/******************************************************************************/
/* lighting_information.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package lighting

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type LightingInformation struct {
	Lights LightCollection
}

// NewLightingInformation reserves at least lightCacheCapacity public cache
// slots. This is a sizing hint, not a limit on registered or rendered lights.
func NewLightingInformation(lightCacheCapacity int) LightingInformation {
	return LightingInformation{
		Lights: LightCollection{
			Cache:    make([]rendering.Light, lightCacheCapacity),
			minCache: lightCacheCapacity,
		},
	}
}

func (l *LightingInformation) Update(point matrix.Vec3) {
	l.Lights.UpdateCache(point)
}
