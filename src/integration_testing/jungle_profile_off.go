//go:build debug && editor && !jungleprofile

package integration_testing

import "kaijuengine.com/rendering"

type jungleProfile struct{}

func (*jungleProfile) register(*rendering.Mesh, int, string, *junglePart)  {}
func (*jungleProfile) begin(*rendering.GPUDevice, int)                     {}
func (*jungleProfile) finish(string, int, int, []rendering.GPUFrameTiming) {}
