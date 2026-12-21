//go:build F64 && !purego

package packet

import "testing"

func TestDoublePacketsSSE2(t *testing.T) {
	prev := hasAVX2
	defer func() { hasAVX2 = prev }()
	hasAVX2 = false
	TestDoublePackets(t)
}
