// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

//go:build arm64

package box3d

func b3DetectSIMDWidth() int {
	return b3SIMDWidth4
}

// IsAVX2Available reports false on ARM64 (NEON 4-wide SIMD is used instead).
func IsAVX2Available() bool {
	return false
}
