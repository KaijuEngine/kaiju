//go:build !purego

package simd

func Backend() string { return "neon" }
