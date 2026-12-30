//go:build amd64

package gibake

import (
	_ "embed"

	"kaijuengine.com/rendering/offscreen"
)

//go:generate dxc -T cs_6_5 -E main -O3 -Fo gpu_dxr.dxil gpu_dxr.hlsl

//go:embed gpu_dxr.dxil
var queryDXIL []byte

func init() {
	runDXR = func(vertices []float32, run offscreen.BatchReplay) error {
		return offscreen.RunDXR(queryDXIL, vertices, gpuRayBatch, run)
	}
}
