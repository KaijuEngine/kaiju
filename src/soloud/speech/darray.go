package speech

// This file corresponds to src/audiosource/speech/darray.h +
// darray.cpp (SoLoud 20200207).
//
// The C++ darray is a growable byte buffer with power-of-two-ish chunk
// growth. The Go port keeps the same fields and growth arithmetic 1:1; the
// only structural difference is that mData is a Go slice, so the realloc +
// memset of the tail becomes make + copy (the new tail is zero by
// construction, exactly like the C++ memset(newdata + mAllocated, 0, ...)).
//
// The zeroed slack beyond mUsed is load-bearing for the port: klatt::synth
// reads a couple of bytes past mElementCount (see the note in klatt.go), and
// in C++ those reads land in this zeroed slack. Speech (core package)
// replicates that by padding the buffer it hands to initsynth.

// Darray mirrors class darray.
type Darray struct {
	// mData mirrors char *mData.
	mData []byte
	// mUsed mirrors int mUsed.
	mUsed int
	// mAllocated mirrors int mAllocated.
	mAllocated int
	// mAllocChunk mirrors int mAllocChunk.
	mAllocChunk int
}

// NewDarray mirrors darray::darray().
func NewDarray() *Darray {
	d := &Darray{}
	d.mAllocChunk = 128
	d.mAllocated = 0
	d.mUsed = 0
	d.mData = nil
	return d
}

// Clear mirrors darray::clear(). free(mData) is a GC no-op; the state reset
// is kept 1:1.
func (d *Darray) Clear() {
	d.mAllocChunk = 128
	d.mAllocated = 0
	d.mUsed = 0
	d.mData = nil
}

// GetDataInPos mirrors darray::getDataInPos(int aPosition): returns a
// pointer to the requested byte, growing the buffer as needed. The C++
// growth loop doubles mAllocChunk while walking newsize up to aPosition.
func (d *Darray) GetDataInPos(aPosition int) *byte {
	if aPosition < d.mAllocated && aPosition < d.mUsed {
		return &d.mData[aPosition]
	}

	if aPosition >= d.mAllocated {
		newsize := d.mAllocated

		for newsize <= aPosition {
			newsize += d.mAllocChunk
			d.mAllocChunk *= 2
		}

		// realloc + memset of the tail: copy keeps the old bytes, the
		// make() zero value covers the memset.
		newdata := make([]byte, newsize)
		copy(newdata, d.mData)

		d.mData = newdata
		d.mAllocated = newsize
	}

	if aPosition >= d.mUsed {
		d.mUsed = aPosition + 1
	}

	return &d.mData[aPosition]
}

// Put mirrors darray::put(int aData).
func (d *Darray) Put(aData int) {
	s := d.GetDataInPos(d.mUsed)

	*s = byte(aData)
}

// GetSize mirrors darray::getSize().
func (d *Darray) GetSize() int {
	return d.mUsed
}

// GetData mirrors darray::getData(). The result is valid until the next
// Put/growth, like the C++ pointer.
func (d *Darray) GetData() []byte {
	return d.mData
}
