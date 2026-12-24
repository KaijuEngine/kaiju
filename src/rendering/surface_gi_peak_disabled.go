//go:build !gipeak

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "kaijuengine.com/rendering/gpu_types"

const surfacePeakEnabled = false

func surfacePeakRelease(*globalUniformBufferSet, bool, *geometryBlock)                          {}
func surfacePeakFree(*GPUDevice, gpu_types.DeviceMemory)                                        {}
func (*GPUDevice) measureSurfacePeak(*globalUniformBufferSet, RenderViewFrame, LightsForRender) {}
