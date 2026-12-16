//go:build (!amd64 && !arm64) || purego

package packet

func Mask2(p *Rays2, minX, minY, maxX, maxY float32) uint8 {
	return Scalar2(p, minX, minY, maxX, maxY)
}

func Mask3(p *Rays3, minX, minY, minZ, maxX, maxY, maxZ float32) uint8 {
	return Scalar3(p, minX, minY, minZ, maxX, maxY, maxZ)
}
