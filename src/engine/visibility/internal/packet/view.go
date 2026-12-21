//go:build !F64

package packet

// ViewRays matches matrix.Float precision for visibility.Scene3D.
type ViewRays = Rays3

func (p *Rays3) Mask(minX, minY, minZ, maxX, maxY, maxZ float32) uint8 {
	return Mask3(p, minX, minY, minZ, maxX, maxY, maxZ)
}
