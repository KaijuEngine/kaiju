//go:build amd64 && !purego

package buildsimd

import "testing"

// Force the SSE2 dispatch path even on AVX2 hardware.
func TestSSE2(t *testing.T) {
	save := hasAVX2
	defer func() { hasAVX2 = save }()
	hasAVX2 = false
	TestBuildKernels(t)
	TestBoundaryBins(t)
}
