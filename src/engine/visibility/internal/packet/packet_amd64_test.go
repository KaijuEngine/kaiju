//go:build amd64 && !purego

package packet

import "testing"

func TestSSE2(t *testing.T) { compareMasks(t, mask2SSE2, mask3SSE2) }
