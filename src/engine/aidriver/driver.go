/******************************************************************************/
/* driver.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

// Package aidriver implements the game-thread operations of an instrumented game.
package aidriver

import (
	"kaijuengine.com/automation/components"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

type driver struct {
	host     *engine.Host
	focused  bool
	schemas  components.Source
	lighting rendering.LightingPreview
	overlay  navigationOverlay
}

// framebufferSize returns the swap-chain pixel dimensions (what a screenshot
// measures). It falls back to the logical window size when no renderer is
// available, which keeps coordinate handling sane in headless scenarios. It
// reads a CPU-side field and is only called on the game-loop thread.
func (d *driver) framebufferSize(winW, winH int) (int, int) {
	fbW, fbH := winW, winH
	if w := d.host.Window; w != nil {
		if gi := w.GpuInstance; gi != nil && gi.IsValid() {
			ext := gi.PrimaryDevice().LogicalDevice.SwapChain.Extent
			if ext.X() > 0 && ext.Y() > 0 {
				fbW, fbH = int(ext.X()), int(ext.Y())
			}
		}
	}
	return fbW, fbH
}
