// Package gi provides opt-in diffuse global illumination for triangle meshes.
// Supply world-space points with winding toward the illuminated side.
package gi

import "kaijuengine.com/matrix"

type Triangle struct {
	P      [3]matrix.Vec3
	Albedo matrix.Vec3
}
type Light struct{ Position, Power matrix.Vec3 }

// Sample stores outgoing linear RGB. Both components already include albedo.
type Sample struct{ Direct, Indirect matrix.Vec3 }

// Stride returns the number of samples on a triangle with n intervals per edge.
func Stride(n int) int { return (n + 1) * (n + 2) / 2 }

// Index addresses the point with barycentrics (n-i-j, i, j)/n in a face.
func Index(n, i, j int) int { return i*(2*n+3-i)/2 + j }
