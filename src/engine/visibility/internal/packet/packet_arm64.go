//go:build arm64 && !purego

package packet

//go:noescape
func Mask2(p *Rays2, minX, minY, maxX, maxY float32) uint8

//go:noescape
func Mask3(p *Rays3, minX, minY, minZ, maxX, maxY, maxZ float32) uint8
