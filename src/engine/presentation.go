// Copyright (c) 2015-present Brent Farris. MIT License.

package engine

import (
	"errors"

	"kaijuengine.com/engine/display"
	"kaijuengine.com/rendering"
)

func (h *Host) presentationDevice() *rendering.GPUDevice {
	if !h.hasValidRenderer() || len(h.Window.GpuInstance.Devices) == 0 {
		return nil
	}
	return h.Window.GpuInstance.PrimaryDevice()
}

// SetPresentMode requests a change from the game thread. A nil error means
// the request was accepted. Check PresentationStatus after the next frame.
func (h *Host) SetPresentMode(mode display.PresentMode) error {
	device := h.presentationDevice()
	if device == nil {
		return errors.New("renderer is not initialized")
	}
	return device.SetPresentMode(mode)
}

// PresentationStatus returns the latest request and the policy in effect.
func (h *Host) PresentationStatus() display.PresentationStatus {
	if device := h.presentationDevice(); device != nil {
		return device.PresentationStatus()
	}
	return display.PresentationStatus{}
}
