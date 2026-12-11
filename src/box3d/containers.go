// SPDX-FileCopyrightText: 2025 Erin Catto
// SPDX-License-Identifier: MIT
//
// Core containers, bit ops, bitset, hash set, id pool, name cache, and allocators.

package box3d

import "math/bits"

// ---- Bit operations (ctz.h) ----

func b3CTZ32(block uint32) uint32  { return uint32(bits.TrailingZeros32(block)) }
func b3CLZ32(value uint32) uint32  { return uint32(bits.LeadingZeros32(value)) }
func b3CTZ64(block uint64) uint32  { return uint32(bits.TrailingZeros64(block)) }
func b3PopCount64(block uint64) int { return bits.OnesCount64(block) }
func b3IsPowerOf2(x int) bool      { return (x & (x - 1)) == 0 }

func b3BoundingPowerOf2(x int) int {
	if x <= 1 {
		return 1
	}
	return 32 - int(b3CLZ32(uint32(x-1)))
}

func b3RoundUpPowerOf2(x int) int {
	if x <= 1 {
		return 1
	}
	return 1 << (32 - int(b3CLZ32(uint32(x-1))))
}

func b3LowerPowerOf2Exponent(x int) int {
	b3Assert(x > 0, "x > 0")
	return 31 - int(b3CLZ32(uint32(x)))
}

// ---- Generic dynamic array (container.h) ----

type b3Array[T any] struct {
	data []T
}

func (a *b3Array[T]) count() int    { return len(a.data) }
func (a *b3Array[T]) capacity() int { return cap(a.data) }

func (a *b3Array[T]) reserve(n int) {
	if cap(a.data) < n {
		newData := make([]T, len(a.data), n)
		copy(newData, a.data)
		a.data = newData
	}
}

func (a *b3Array[T]) resize(n int) {
	if cap(a.data) < n {
		newData := make([]T, n, n)
		copy(newData, a.data)
		a.data = newData
	} else {
		oldLen := len(a.data)
		a.data = a.data[:n]
		if n > oldLen {
			var zero T
			for i := oldLen; i < n; i++ {
				a.data[i] = zero
			}
		}
	}
}

func (a *b3Array[T]) push(v T) {
	if len(a.data) >= cap(a.data) {
		newCap := cap(a.data) * 2
		if newCap == 0 {
			newCap = 8
		}
		a.reserve(newCap)
	}
	a.data = append(a.data, v)
}

func (a *b3Array[T]) emplace() *T {
	if len(a.data) >= cap(a.data) {
		newCap := cap(a.data) * 2
		if newCap == 0 {
			newCap = 16
		}
		a.reserve(newCap)
	}
	var zero T
	a.data = append(a.data, zero)
	return &a.data[len(a.data)-1]
}

func (a *b3Array[T]) addIndex() int {
	a.emplace()
	return len(a.data) - 1
}

func (a *b3Array[T]) pop() T {
	b3Assert(len(a.data) > 0, "pop empty array")
	last := a.data[len(a.data)-1]
	var zero T
	a.data[len(a.data)-1] = zero
	a.data = a.data[:len(a.data)-1]
	return last
}

func (a *b3Array[T]) removeSwap(index int) int {
	b3Assert(0 <= index && index < len(a.data), "Array index out of bounds")
	last := len(a.data) - 1
	if index != last {
		a.data[index] = a.data[last]
		var zero T
		a.data[last] = zero
		a.data = a.data[:last]
		return last
	}
	var zero T
	a.data[last] = zero
	a.data = a.data[:last]
	return NullIndex
}

func (a *b3Array[T]) appendSlice(src []T) {
	n := len(src)
	if len(a.data)+n > cap(a.data) {
		req := len(a.data) + n
		newCap := 8
		if req > 2 {
			newCap = req + (req >> 1)
		}
		a.reserve(newCap)
	}
	a.data = append(a.data, src...)
}

func (a *b3Array[T]) clear() {
	a.data = a.data[:0]
}

func (a *b3Array[T]) destroy() {
	a.data = nil
}

// ---- BitSet (bitset.h / bitset.c) ----

type b3BitSet struct {
	bits          []uint64
	blockCapacity uint32
	blockCount    uint32
}

func b3CreateBitSet(bitCapacity uint32) b3BitSet {
	blockCapacity := (bitCapacity + 63) / 64
	return b3BitSet{
		bits:          make([]uint64, blockCapacity),
		blockCapacity: blockCapacity,
		blockCount:    0,
	}
}

func b3DestroyBitSet(bitSet *b3BitSet) {
	bitSet.bits = nil
	bitSet.blockCapacity = 0
	bitSet.blockCount = 0
}

func b3SetBitCountAndClear(bitSet *b3BitSet, bitCount uint32) {
	blockCount := (bitCount + 63) / 64
	if bitSet.blockCapacity < blockCount {
		newBitCapacity := bitCount + (bitCount >> 1)
		*bitSet = b3CreateBitSet(newBitCapacity)
	}
	bitSet.blockCount = blockCount
	clear(bitSet.bits[:blockCount])
}

func b3GrowBitSet(bitSet *b3BitSet, blockCount uint32) {
	b3Assert(blockCount > bitSet.blockCount, "blockCount > bitSet.blockCount")
	if blockCount > bitSet.blockCapacity {
		newCap := blockCount + blockCount/2
		newBits := make([]uint64, newCap)
		copy(newBits, bitSet.bits[:bitSet.blockCapacity])
		bitSet.bits = newBits
		bitSet.blockCapacity = newCap
	}
	bitSet.blockCount = blockCount
}

func b3InPlaceUnion(setA, setB *b3BitSet) {
	b3Assert(setA.blockCount == setB.blockCount, "setA.blockCount == setB.blockCount")
	for i := uint32(0); i < setA.blockCount; i++ {
		setA.bits[i] |= setB.bits[i]
	}
}

func b3SetBit(bitSet *b3BitSet, bitIndex uint32) {
	blockIndex := bitIndex / 64
	b3Assert(blockIndex < bitSet.blockCount, "blockIndex < bitSet.blockCount")
	bitSet.bits[blockIndex] |= uint64(1) << (bitIndex % 64)
}

func b3SetBitGrow(bitSet *b3BitSet, bitIndex uint32) {
	blockIndex := bitIndex / 64
	if blockIndex >= bitSet.blockCount {
		b3GrowBitSet(bitSet, blockIndex+1)
	}
	bitSet.bits[blockIndex] |= uint64(1) << (bitIndex % 64)
}

func b3ClearBit(bitSet *b3BitSet, bitIndex uint32) {
	blockIndex := bitIndex / 64
	if blockIndex >= bitSet.blockCount {
		return
	}
	bitSet.bits[blockIndex] &^= uint64(1) << (bitIndex % 64)
}

func b3GetBit(bitSet *b3BitSet, bitIndex uint32) bool {
	blockIndex := bitIndex / 64
	if blockIndex >= bitSet.blockCount {
		return false
	}
	return (bitSet.bits[blockIndex] & (uint64(1) << (bitIndex % 64))) != 0
}

func b3CountSetBits(bitSet *b3BitSet) int {
	popCount := 0
	for i := uint32(0); i < bitSet.blockCount; i++ {
		popCount += b3PopCount64(bitSet.bits[i])
	}
	return popCount
}

func b3GetBitSetBytes(bitSet *b3BitSet) int {
	return int(bitSet.blockCapacity) * 8
}

// ---- IdPool (id_pool.h / id_pool.c) ----

type b3IdPool struct {
	freeArray b3Array[int]
	nextIndex int
}

func b3CreateIdPool() b3IdPool {
	var pool b3IdPool
	pool.freeArray.reserve(32)
	return pool
}

func b3DestroyIdPool(pool *b3IdPool) {
	pool.freeArray.destroy()
	*pool = b3IdPool{}
}

func b3AllocId(pool *b3IdPool) int {
	if pool.freeArray.count() > 0 {
		return pool.freeArray.pop()
	}
	id := pool.nextIndex
	pool.nextIndex++
	return id
}

func b3FreeId(pool *b3IdPool, id int) {
	b3Assert(pool.nextIndex > 0, "nextIndex > 0")
	b3Assert(0 <= id && id < pool.nextIndex, "0 <= id < nextIndex")
	pool.freeArray.push(id)
}

func b3ValidateFreeId(pool *b3IdPool, id int) {
	if !b3ValidationEnabled {
		return
	}
	for _, v := range pool.freeArray.data {
		if v == id {
			return
		}
	}
	b3Assert(false, "id not in freeArray")
}

func b3GetIdCount(pool *b3IdPool) int    { return pool.nextIndex - pool.freeArray.count() }
func b3GetIdCapacity(pool *b3IdPool) int { return pool.nextIndex }
func b3GetIdBytes(pool *b3IdPool) int    { return pool.freeArray.capacity() * 4 }

// ---- HashSet (table.h / table.c) ----

func b3KeyHash(key uint64) uint32 {
	h := key
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return uint32(h)
}

func b3ShapePairKey(s1, s2, c int) uint64 {
	if s1 < s2 {
		return (uint64(ShapeMask&s1) << (64 - ShapePower)) |
			(uint64(ShapeMask&s2) << (64 - 2*ShapePower)) |
			uint64(ChildMask&c)
	}
	return (uint64(ShapeMask&s2) << (64 - ShapePower)) |
		(uint64(ShapeMask&s1) << (64 - 2*ShapePower)) |
		uint64(ChildMask&c)
}

type b3SetItem struct {
	key  uint64
	hash uint32
}

type b3HashSet struct {
	items    []b3SetItem
	capacity uint32
	count    uint32
}

func b3CreateSet(capacity int32) b3HashSet {
	var capPow2 uint32 = 16
	if capacity > 16 {
		capPow2 = uint32(b3RoundUpPowerOf2(int(capacity)))
	}
	return b3HashSet{
		items:    make([]b3SetItem, capPow2),
		capacity: capPow2,
		count:    0,
	}
}

func b3DestroySet(set *b3HashSet) {
	set.items = nil
	set.capacity = 0
	set.count = 0
}

func b3ClearSet(set *b3HashSet) {
	set.count = 0
	clear(set.items)
}

func b3FindSlot(set *b3HashSet, key uint64, hash uint32) int32 {
	mask := set.capacity - 1
	index := int32(hash & mask)
	items := set.items
	for items[index].hash != 0 && items[index].key != key {
		index = int32((uint32(index) + 1) & mask)
	}
	return index
}

func b3AddKeyHaveCapacity(set *b3HashSet, key uint64, hash uint32) {
	index := b3FindSlot(set, key, hash)
	b3Assert(set.items[index].hash == 0, "empty slot")
	set.items[index].key = key
	set.items[index].hash = hash
	set.count++
}

func b3GrowTable(set *b3HashSet) {
	oldCount := set.count
	oldItems := set.items
	set.count = 0
	set.capacity *= 2
	set.items = make([]b3SetItem, set.capacity)
	for _, item := range oldItems {
		if item.hash == 0 {
			continue
		}
		b3AddKeyHaveCapacity(set, item.key, item.hash)
	}
	b3Assert(set.count == oldCount, "set.count == oldCount")
}

func b3ContainsKey(set *b3HashSet, key uint64) bool {
	b3Assert(key != 0, "key != 0")
	hash := b3KeyHash(key)
	index := b3FindSlot(set, key, hash)
	return set.items[index].key == key
}

func b3ContainsHashedKey(set *b3HashSet, key uint64, hash uint32) bool {
	b3Assert(key != 0, "key != 0")
	index := b3FindSlot(set, key, hash)
	return set.items[index].key == key
}

func b3GetHashSetBytes(set *b3HashSet) int {
	return int(set.capacity) * 16
}

func b3AddKey(set *b3HashSet, key uint64) bool {
	b3Assert(key != 0, "key != 0")
	hash := b3KeyHash(key)
	b3Assert(hash != 0, "hash != 0")
	index := b3FindSlot(set, key, hash)
	if set.items[index].hash != 0 {
		b3Assert(set.items[index].hash == hash && set.items[index].key == key, "duplicate key")
		return true
	}
	if 2*set.count >= set.capacity {
		b3GrowTable(set)
	}
	b3AddKeyHaveCapacity(set, key, hash)
	return false
}

func b3RemoveKey(set *b3HashSet, key uint64) bool {
	hash := b3KeyHash(key)
	i := b3FindSlot(set, key, hash)
	items := set.items
	if items[i].hash == 0 {
		return false
	}
	items[i] = b3SetItem{}
	b3Assert(set.count > 0, "set.count > 0")
	set.count--

	j := i
	mask := set.capacity - 1
	for {
		j = int32((uint32(j) + 1) & mask)
		if items[j].hash == 0 {
			break
		}
		k := int32(items[j].hash & mask)
		if i <= j {
			if i < k && k <= j {
				continue
			}
		} else {
			if i < k || k <= j {
				continue
			}
		}
		items[i] = items[j]
		items[j] = b3SetItem{}
		i = j
	}
	return true
}

// ---- NameCache (name_cache.h / name_cache.c) ----

const b3NullName uint32 = 0

type b3NameEntry struct {
	hash   uint32
	length int
	name   string
}

type b3NameCache struct {
	entries []b3NameEntry
	byHash  map[uint32]int
}

func b3Hash32(data []byte) uint32 {
	const (
		fnv32OffsetBasis uint32 = 0x811c9dc5
		fnv32Prime       uint32 = 0x01000193
	)
	h := fnv32OffsetBasis
	for _, b := range data {
		h ^= uint32(b)
		h *= fnv32Prime
	}
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h
}

func b3CreateNameCache() b3NameCache {
	return b3NameCache{
		byHash: make(map[uint32]int),
	}
}

func b3DestroyNameCache(cache *b3NameCache) {
	cache.entries = nil
	cache.byHash = nil
}

func b3AddName(cache *b3NameCache, name string) uint32 {
	if len(name) == 0 {
		return b3NullName
	}
	id := b3Hash32([]byte(name))
	if id == 0 {
		id = 1
	}
	if cache.byHash == nil {
		cache.byHash = make(map[uint32]int)
	}
	if idx, ok := cache.byHash[id]; ok {
		if cache.entries[idx].name != name {
			b3Log("Hash collision on %s", name)
		}
		return id
	}
	idx := len(cache.entries)
	cache.entries = append(cache.entries, b3NameEntry{
		hash:   id,
		length: len(name),
		name:   name,
	})
	cache.byHash[id] = idx
	return id
}

func b3FindName(cache *b3NameCache, id uint32) (string, bool) {
	if cache.byHash == nil {
		return "", false
	}
	if idx, ok := cache.byHash[id]; ok {
		return cache.entries[idx].name, true
	}
	return "", false
}

func b3FindNameWithDefault(cache *b3NameCache, id uint32, def string) string {
	if name, ok := b3FindName(cache, id); ok {
		return name
	}
	return def
}

func b3LoadName(cache *b3NameCache, id uint32, name string) {
	if len(name) == 0 || id == b3NullName {
		return
	}
	if cache.byHash == nil {
		cache.byHash = make(map[uint32]int)
	}
	if _, ok := cache.byHash[id]; ok {
		return
	}
	idx := len(cache.entries)
	cache.entries = append(cache.entries, b3NameEntry{
		hash:   id,
		length: len(name),
		name:   name,
	})
	cache.byHash[id] = idx
}

// ---- Stack & Arena & BlockAllocator (arena_allocator.c, block_allocator.c) ----

const b3MaxStackEntries = 32
const b3ArenaAlignment = 16
const b3BlockExponent = 8
const b3BlockSize = 1 << b3BlockExponent
const b3BlockAlignment = 16

type b3StackEntry struct {
	data       []byte
	name       string
	size       int
	usedMalloc bool
}

type b3Stack struct {
	memory        []byte
	capacity      int
	index         int
	allocation    int
	maxAllocation int
	entries       [b3MaxStackEntries]b3StackEntry
	entryCount    int
}

func b3CreateStack(capacity int) b3Stack {
	b3Assert(capacity >= 0, "capacity >= 0")
	var mem []byte
	if capacity > 0 {
		mem = make([]byte, capacity)
	}
	return b3Stack{memory: mem, capacity: capacity}
}

func b3DestroyStack(stack *b3Stack) {
	stack.memory = nil
	stack.capacity = 0
}

func b3StackAlloc(stack *b3Stack, size int, name string) []byte {
	if stack.entryCount == b3MaxStackEntries {
		b3Assert(false, "stack entry overflow")
		return nil
	}
	alignedSize := ((size - 1) | (b3Alignment - 1)) + 1
	var entry b3StackEntry
	entry.size = alignedSize
	entry.name = name
	if stack.index+alignedSize > stack.capacity {
		entry.data = make([]byte, alignedSize)
		entry.usedMalloc = true
	} else {
		entry.data = stack.memory[stack.index : stack.index+alignedSize]
		entry.usedMalloc = false
		stack.index += alignedSize
	}
	stack.allocation += alignedSize
	if stack.allocation > stack.maxAllocation {
		stack.maxAllocation = stack.allocation
	}
	stack.entries[stack.entryCount] = entry
	stack.entryCount++
	return entry.data
}

func b3StackFree(stack *b3Stack, mem []byte) {
	b3Assert(stack.entryCount > 0, "entryCount > 0")
	entry := &stack.entries[stack.entryCount-1]
	b3Assert(len(mem) == len(entry.data), "LIFO stack free")
	if !entry.usedMalloc {
		stack.index -= entry.size
	}
	stack.allocation -= entry.size
	stack.entryCount--
	stack.entries[stack.entryCount] = b3StackEntry{}
}

func b3GrowStack(stack *b3Stack) {
	b3Assert(stack.allocation == 0, "stack must not be in use")
	if stack.maxAllocation > stack.capacity {
		stack.capacity = stack.maxAllocation + stack.maxAllocation/2
		stack.memory = make([]byte, stack.capacity)
	}
}

type b3BlockAllocator[T any] struct {
	blocks          [][]T
	freeList        []*T
	nextIndex       int
	allocationCount int
}

func b3CreateBlockAllocator[T any](initialCount int) b3BlockAllocator[T] {
	var a b3BlockAllocator[T]
	if initialCount > 0 {
		count := (initialCount + b3BlockSize - 1) >> b3BlockExponent
		a.blocks = make([][]T, count)
		for i := range a.blocks {
			a.blocks[i] = make([]T, b3BlockSize)
		}
	}
	return a
}

func b3DestroyBlockAllocator[T any](a *b3BlockAllocator[T]) {
	a.blocks = nil
	a.freeList = nil
	a.nextIndex = 0
	a.allocationCount = 0
}

func b3AllocateElement[T any](a *b3BlockAllocator[T]) *T {
	a.allocationCount++
	if n := len(a.freeList); n > 0 {
		elem := a.freeList[n-1]
		a.freeList = a.freeList[:n-1]
		return elem
	}
	index := a.nextIndex
	a.nextIndex++
	reqBlocks := (index >> b3BlockExponent) + 1
	for len(a.blocks) < reqBlocks {
		a.blocks = append(a.blocks, make([]T, b3BlockSize))
	}
	blockIndex := index >> b3BlockExponent
	blockOffset := index & (b3BlockSize - 1)
	return &a.blocks[blockIndex][blockOffset]
}

func b3FreeElement[T any](a *b3BlockAllocator[T], elem *T) {
	b3Assert(elem != nil, "elem != nil")
	b3Assert(a.allocationCount > 0, "allocationCount > 0")
	a.allocationCount--
	var zero T
	*elem = zero
	a.freeList = append(a.freeList, elem)
}
