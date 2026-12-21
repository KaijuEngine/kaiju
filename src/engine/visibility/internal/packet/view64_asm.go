//go:build F64 && !purego && (amd64 || arm64)

package packet

//go:noescape
func mask64(p *ViewRays, minX, minY, minZ, maxX, maxY, maxZ float64) uint8
