/******************************************************************************/
/* ui_scale.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"math"
	"os"
	"strconv"
)

// UIScale is the legacy process default. Window-aware code uses Window.UIScale.
var UIScale, hasUIScaleOverride = parseUIScale(os.Getenv("KAIJU_UI_SCALE"))

// HasUIScaleOverride distinguishes an explicit scale of 1 from the default.
func HasUIScaleOverride() bool { return hasUIScaleOverride }

// UIScaleFor supports legacy dimensions and render caches without a window.
func UIScaleFor(source any) float32 {
	if s, ok := source.(interface{ UIScale() float32 }); ok {
		return s.UIScale()
	}
	return UIScale
}

func parseUIScale(raw string) (float32, bool) {
	if raw == "" {
		return 1, false
	}
	scale, err := strconv.ParseFloat(raw, 32)
	if err != nil || scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return 1, false
	}
	return float32(scale), true
}
