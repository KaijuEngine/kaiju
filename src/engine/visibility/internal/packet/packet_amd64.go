//go:build amd64 && !purego

package packet

import "golang.org/x/sys/cpu"

var hasAVX2 = cpu.X86.HasAVX2

//go:noescape
func Mask2(p *Rays2, minX, minY, maxX, maxY float32) uint8

//go:noescape
func Mask3(p *Rays3, minX, minY, minZ, maxX, maxY, maxZ float32) uint8

//go:noescape
func mask2SSE2(p *Rays2, minX, minY, maxX, maxY float32) uint8

//go:noescape
func mask3SSE2(p *Rays3, minX, minY, minZ, maxX, maxY, maxZ float32) uint8
