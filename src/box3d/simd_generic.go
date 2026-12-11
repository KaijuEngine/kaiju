// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

//go:build !amd64 && !arm64

package box3d

func b3DetectSIMDWidth() int {
	return b3SIMDWidth4
}

// IsAVX2Available reports false on architectures using the pure-Go scalar fallback.
func IsAVX2Available() bool {
	return false
}
