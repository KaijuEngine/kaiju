//go:build !gipeak

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "kaijuengine.com/rendering/gpu_types"

const surfacePeakEnabled = false

func surfacePeakRelease(*globalUniformBufferSet, bool, *geometryBlock)                          {}
func surfacePeakFree(*GPUDevice, gpu_types.DeviceMemory)                                        {}
func surfacePeakFreeMemory(*GPULogicalDevice, gpu_types.DeviceMemory)                           {}
func surfacePeakShared(*GPUDevice, gpu_types.DeviceMemory, uint64, string)                      {}
func surfacePeakOwned(*GPUDevice, gpu_types.DeviceMemory, uint64, string)                       {}
func surfacePeakMesh(*GPUDevice, *geometryBlock)                                                {}
func surfacePeakBuild(bool, []uint32, []uint32, [][]uint32, int, int, int)                      {}
func (*GPUDevice) measureSurfacePeak(*globalUniformBufferSet, RenderViewFrame, LightsForRender) {}
