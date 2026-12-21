//go:build !purego

package simd

import "testing"

func TestSSE2Queries(t *testing.T) {
	compareQueries(t, kernels{boxSSE2, triangleSSE2, packetBoxSSE2, packetTriangleSSE2})
}
