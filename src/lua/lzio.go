// LuaPort: resources/lua-5.5.1/src/lzio.c
//
// 1:1 port of the Lua 5.5.1 buffered streams (ZIO, Mbuffer).
//
// The C code uses a raw 'z->p' pointer advanced with pointer arithmetic. In
// Go, the reader block is an opaque unsafe.Pointer, so 'unsafe.Add' on it is
// not checkptr-verifiable. Instead, ZIO keeps a Go []byte view ('Buf') as the
// canonical buffer and derives 'P = unsafe.SliceData(Buf)' whenever a raw
// address is needed (luaZ_getaddr). This keeps semantics identical while
// staying checkptr-clean.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "unsafe"

const EOZ = -1 // end of stream

// ZIO is a buffered stream.
type ZIO struct {
	N      uint64 // bytes still unread
	P      *byte  // current position in buffer (derived from Buf)
	Buf    []byte // current buffer view (canonical, checkptr-tracked)
	Reader Reader // reader function
	Data   any    // additional data
	L      *State // Lua state (for reader)
}

func zgetc(z *ZIO) int {
	if z.N > 0 {
		z.N--
		c := int(z.Buf[0])
		z.Buf = z.Buf[1:]
		z.P = unsafe.SliceData(z.Buf)
		return c
	}
	return luaZ_fill(z)
}

// Mbuffer is a buffer for tokens.
type Mbuffer struct {
	Buffer   *byte
	N        uint64
	Buffsize uint64
}

func luaZ_initbuffer(buff *Mbuffer) { buff.Buffer = nil; buff.Buffsize = 0 }
func luaZ_buffer(buff *Mbuffer) *byte { return buff.Buffer }
func luaZ_sizebuffer(buff *Mbuffer) uint64 { return buff.Buffsize }
func luaZ_bufflen(buff *Mbuffer) uint64 { return buff.N }
func luaZ_buffremove(buff *Mbuffer, i uint64) { buff.N -= i }
func luaZ_resetbuffer(buff *Mbuffer)         { buff.N = 0 }

// luaZBuffIndex returns &buff.Buffer[i].
func luaZBuffIndex(buff *Mbuffer, i uint64) *byte {
	return (*byte)(unsafe.Add(unsafe.Pointer(buff.Buffer), i))
}

// luaZ_resizebuffer resizes an Mbuffer (lzio.h macro).
func luaZ_resizebuffer(L *State, buff *Mbuffer, size uint64) {
	buff.Buffer = (*byte)(luaM_reallocvchar(L, unsafe.Pointer(buff.Buffer), int(buff.Buffsize), int(size)))
	buff.Buffsize = size
}

// luaZ_freebuffer frees an Mbuffer (lzio.h macro).
func luaZ_freebuffer(L *State, buff *Mbuffer) {
	luaZ_resizebuffer(L, buff, 0)
}

// luaZ_fill fills the buffer from the reader (lzio.c).
func luaZ_fill(z *ZIO) int {
	L := z.L
	buff, size := z.Reader(L, z.Data)
	if buff == nil || size == 0 {
		return EOZ
	}
	z.N = uint64(size) - 1 // discount char being returned
	z.Buf = unsafe.Slice((*byte)(buff), size)
	z.P = unsafe.SliceData(z.Buf)
	c := int(z.Buf[0])
	z.Buf = z.Buf[1:]
	z.P = unsafe.SliceData(z.Buf)
	return c
}

// luaZ_init initializes a ZIO.
func luaZ_init(L *State, z *ZIO, reader Reader, data any) {
	z.L = L
	z.Reader = reader
	z.Data = data
	z.N = 0
	z.P = nil
	z.Buf = nil
}

// checkbuffer ensures the buffer has at least one byte.
func checkbuffer(z *ZIO) int {
	if z.N == 0 {
		c := luaZ_fill(z)
		if c == EOZ {
			return 0
		}
		// C: z->n++; z->p--;  — luaZ_fill consumed the first byte (returned
		// as 'c' by luaZ_fill) and discarded it from the buffer; put the
		// REAL byte back (Go cannot do p-- on an opaque block).
		z.N++ // luaZ_fill consumed first byte; put it back
		z.Buf = append([]byte{byte(c)}, z.Buf...)
		z.P = unsafe.SliceData(z.Buf)
	}
	return 1
}

// luaZ_read reads n bytes; returns number of missing bytes.
func luaZ_read(z *ZIO, b *byte, n uint64) uint64 {
	dst := unsafe.Slice(b, n)
	for n > 0 {
		if checkbuffer(z) == 0 {
			return n
		}
		m := uint64(n)
		if z.N < m {
			m = z.N
		}
		copy(dst[:m], z.Buf[:m])
		z.N -= m
		z.Buf = z.Buf[m:]
		z.P = unsafe.SliceData(z.Buf)
		dst = dst[m:]
		n -= m
	}
	return 0
}

// luaZ_getaddr returns an address to n bytes that must remain valid.
func luaZ_getaddr(z *ZIO, n uint64) unsafe.Pointer {
	if checkbuffer(z) == 0 {
		return nil
	}
	if z.N < n {
		return nil // block not whole; cannot give an address
	}
	res := unsafe.Pointer(unsafe.SliceData(z.Buf))
	z.N -= n
	z.Buf = z.Buf[n:]
	z.P = unsafe.SliceData(z.Buf)
	return res
}
