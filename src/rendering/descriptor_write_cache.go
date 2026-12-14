/******************************************************************************/
/* descriptor_write_cache.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"hash/maphash"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
)

const descriptorSignatureOffset uint64 = 14695981039346656037
const descriptorSignaturePrime uint64 = 1099511628211

type DescriptorWriteSignature struct {
	hash uint64
}

func NewDescriptorWriteSignature() DescriptorWriteSignature {
	return DescriptorWriteSignature{hash: descriptorSignatureOffset}
}

func (s *DescriptorWriteSignature) AddUint64(value uint64) {
	s.hash ^= value
	s.hash *= descriptorSignaturePrime
}

func (s *DescriptorWriteSignature) AddInt(value int) {
	s.AddUint64(uint64(value))
}

func (s *DescriptorWriteSignature) AddUintptr(value uintptr) {
	s.AddUint64(uint64(value))
}

// Descriptor signatures live only in this process. Hash whole material IDs
// with the runtime's string hash, including UTF-8 continuation bytes.
var descriptorStringSeed = maphash.MakeSeed()

func (s *DescriptorWriteSignature) AddString(value string) {
	s.AddUint64(maphash.String(descriptorStringSeed, value))
}

func (s *DescriptorWriteSignature) AddPointer(value unsafe.Pointer) {
	s.AddUintptr(uintptr(value))
}

func (s *DescriptorWriteSignature) AddHandle(handle gpu_types.GpuHandle) {
	s.AddPointer(handle.Handle)
}

func (s DescriptorWriteSignature) Equal(other DescriptorWriteSignature) bool {
	return s.hash == other.hash
}

type DescriptorWriteCache struct {
	signatures [maxFramesInFlight]DescriptorWriteSignature
	valid      [maxFramesInFlight]bool
}

func (c *DescriptorWriteCache) ShouldWrite(frame int, signature DescriptorWriteSignature) bool {
	if frame >= 0 && frame < len(c.signatures) && c.valid[frame] && c.signatures[frame].Equal(signature) {
		return false
	}
	if frame >= 0 && frame < len(c.signatures) {
		c.signatures[frame] = signature
		c.valid[frame] = true
	}
	return true
}

func (c *DescriptorWriteCache) Invalidate() {
	clear(c.valid[:])
}
