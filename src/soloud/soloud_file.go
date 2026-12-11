package soloud

// This file corresponds to include/soloud_file.h + src/core/soloud_file.cpp
// (SoLoud 20200207).
//
// The Soloud_Filehack_* stdio shims at the end of the C++ file exist purely to
// satisfy the stdio.h hijack (soloud_file_hack_on.h) used by the vendored C
// decoders. Per plan §3.8 the Go decoder ports take the File interface
// directly instead of FILE*, so the shims have no Go counterpart.

import (
	"io"
	"os"
)

// File mirrors the abstract class SoLoud::File (soloud_file.h).
//
// C++ virtuals map 1:1 to interface methods; the non-virtual base methods
// read8/read16/read32 are the package-level Read8/Read16/Read32 helpers
// below (Go interfaces cannot carry default implementations).
type File interface {
	// Eof mirrors int eof(). Returns non-zero once a read has hit the end
	// of the file (feof semantics for DiskFile).
	Eof() int
	// Read mirrors unsigned int read(unsigned char *aDst, unsigned int aBytes).
	// aBytes is len(aDst); the return value is the number of bytes read.
	Read(aDst []byte) uint32
	// Length mirrors unsigned int length().
	Length() uint32
	// Seek mirrors void seek(int aOffset): an absolute seek (SEEK_SET).
	// Negative offsets are interpreted from the end of the data.
	Seek(aOffset int)
	// Pos mirrors unsigned int pos().
	Pos() uint32
	// GetFilePtr mirrors virtual FILE *getFilePtr() (default: null). The Go
	// decoders never use a stdio handle, so implementations return nil.
	GetFilePtr() *os.File
	// GetMemPtr mirrors virtual const unsigned char *getMemPtr()
	// (default: null).
	GetMemPtr() []byte
}

// Read8 mirrors File::read8(): reads one byte, returning 0 on EOF.
// The C++ code reads into an unsigned char, so the result is 0..255.
func Read8(f File) uint32 {
	var d [1]byte
	if f.Read(d[:]) != 1 {
		return 0
	}
	return uint32(d[0])
}

// Read16 mirrors File::read16(): reads two bytes into an unsigned short.
// The C++ code reads raw memory on the reference x86 build, i.e. native
// little-endian order; keep little-endian for parity.
func Read16(f File) uint32 {
	var d [2]byte
	if f.Read(d[:]) != 2 {
		return 0
	}
	return uint32(d[0]) | uint32(d[1])<<8
}

// Read32 mirrors File::read32(): reads four bytes into an unsigned int
// (little-endian on the reference x86 build).
func Read32(f File) uint32 {
	var d [4]byte
	if f.Read(d[:]) != 4 {
		return 0
	}
	return uint32(d[0]) | uint32(d[1])<<8 | uint32(d[2])<<16 | uint32(d[3])<<24
}

// DiskFile mirrors class DiskFile: a file on disk, backed by os.File instead
// of FILE*.
type DiskFile struct {
	mFileHandle *os.File
	// mEof mirrors the feof() flag: set only after a read attempt has hit
	// the end of the file, not merely when the position is at the end.
	mEof int
}

// NewDiskFile mirrors DiskFile::DiskFile() (mFileHandle = 0).
func NewDiskFile() *DiskFile {
	return &DiskFile{}
}

// NewDiskFileFromHandle mirrors DiskFile::DiskFile(FILE *fp).
func NewDiskFileFromHandle(fp *os.File) *DiskFile {
	return &DiskFile{mFileHandle: fp}
}

// Open mirrors result DiskFile::open(const char *aFilename).
func (df *DiskFile) Open(aFilename string) Result {
	if aFilename == "" {
		return INVALID_PARAMETER
	}
	f, err := os.Open(aFilename)
	if err != nil {
		return FILE_NOT_FOUND
	}
	df.mFileHandle = f
	df.mEof = 0
	return SO_NO_ERROR
}

// Read mirrors DiskFile::read(). fread() keeps reading until the buffer is
// full or EOF, so loop over the (possibly short) os.File reads.
func (df *DiskFile) Read(aDst []byte) uint32 {
	if df.mFileHandle == nil {
		return 0
	}
	total := 0
	for total < len(aDst) {
		n, err := df.mFileHandle.Read(aDst[total:])
		total += n
		if err != nil {
			if err == io.EOF {
				df.mEof = 1
			}
			break
		}
	}
	return uint32(total)
}

// Length mirrors DiskFile::length(): the ftell/fseek round-trip that reports
// the file size without disturbing the current position.
func (df *DiskFile) Length() uint32 {
	if df.mFileHandle == nil {
		return 0
	}
	pos := df.Pos()
	end, err := df.mFileHandle.Seek(0, io.SeekEnd)
	if err != nil {
		return 0
	}
	df.mFileHandle.Seek(int64(pos), io.SeekStart)
	return uint32(end)
}

// Seek mirrors DiskFile::seek(int aOffset): absolute (SEEK_SET).
func (df *DiskFile) Seek(aOffset int) {
	if df.mFileHandle != nil {
		df.mFileHandle.Seek(int64(aOffset), io.SeekStart)
	}
}

// Pos mirrors DiskFile::pos().
func (df *DiskFile) Pos() uint32 {
	if df.mFileHandle == nil {
		return 0
	}
	n, _ := df.mFileHandle.Seek(0, io.SeekCurrent)
	return uint32(n)
}

// Eof mirrors DiskFile::eof().
func (df *DiskFile) Eof() int {
	return df.mEof
}

// GetFilePtr mirrors DiskFile::getFilePtr(). Kept for API parity; the Go
// decoders take the File interface directly and must not use a stdio handle.
func (df *DiskFile) GetFilePtr() *os.File {
	return nil
}

// GetMemPtr mirrors the File base default (null).
func (df *DiskFile) GetMemPtr() []byte {
	return nil
}

// Close mirrors the ~DiskFile() fclose. Go has no destructors; owners of a
// DiskFile call Close when done (mirroring the C++ ownership rule: the
// DiskFile closes the handle it opened).
func (df *DiskFile) Close() {
	if df.mFileHandle != nil {
		df.mFileHandle.Close()
		df.mFileHandle = nil
	}
}

// MemoryFile mirrors class MemoryFile: an in-memory buffer.
type MemoryFile struct {
	// mDataPtr mirrors const unsigned char *mDataPtr (the readable data).
	mDataPtr []byte
	// mDataLength mirrors unsigned int mDataLength.
	mDataLength uint32
	// mOffset mirrors unsigned int mOffset.
	mOffset uint32
	// mDataOwned mirrors bool mDataOwned. Ownership is a GC no-op in Go but
	// is kept so call sites and re-open logic stay 1:1.
	mDataOwned bool
}

// NewMemoryFile mirrors MemoryFile::MemoryFile().
func NewMemoryFile() *MemoryFile {
	return &MemoryFile{}
}

// OpenMem mirrors result MemoryFile::openMem(const unsigned char *aData,
// unsigned int aDataLength, bool aCopy, bool aTakeOwnership).
func (mf *MemoryFile) OpenMem(aData []byte, aDataLength uint32, aCopy bool, aTakeOwnership bool) Result {
	if aData == nil || aDataLength == 0 {
		return INVALID_PARAMETER
	}

	if mf.mDataOwned {
		// delete[] mDataPtr — GC no-op, but the 1:1 state reset is kept.
		mf.mDataPtr = nil
	}
	mf.mOffset = 0

	mf.mDataLength = aDataLength

	if aCopy {
		mf.mDataOwned = true
		mf.mDataPtr = make([]byte, aDataLength)
		copy(mf.mDataPtr, aData[:aDataLength])
		return SO_NO_ERROR
	}

	mf.mDataPtr = aData[:aDataLength]
	mf.mDataOwned = aTakeOwnership
	return SO_NO_ERROR
}

// OpenToMem mirrors result MemoryFile::openToMem(const char *aFilename):
// loads a whole file into memory.
func (mf *MemoryFile) OpenToMem(aFilename string) Result {
	if aFilename == "" {
		return INVALID_PARAMETER
	}
	if mf.mDataOwned {
		mf.mDataPtr = nil
	}
	mf.mOffset = 0

	df := NewDiskFile()
	res := df.Open(aFilename)
	if res != SO_NO_ERROR {
		return res
	}
	// The C++ DiskFile is a stack object whose destructor closes the
	// handle when openToMem returns; mirror that observable behavior.
	defer df.Close()

	mf.mDataLength = df.Length()
	mf.mDataPtr = make([]byte, mf.mDataLength)
	df.Read(mf.mDataPtr)
	mf.mDataOwned = true
	return SO_NO_ERROR
}

// OpenFileToMem mirrors result MemoryFile::openFileToMem(File *aFile).
func (mf *MemoryFile) OpenFileToMem(aFile File) Result {
	if aFile == nil {
		return INVALID_PARAMETER
	}
	if mf.mDataOwned {
		mf.mDataPtr = nil
	}
	mf.mOffset = 0

	mf.mDataLength = aFile.Length()
	mf.mDataPtr = make([]byte, mf.mDataLength)
	aFile.Read(mf.mDataPtr)
	mf.mDataOwned = true
	return SO_NO_ERROR
}

// Read mirrors MemoryFile::read(). Note the C++ quirk: the comparison is
// >= (not >), so reaching exactly the end also clamps aBytes to the
// remaining length. mDataLength - mOffset could wrap for mOffset >
// mDataLength, but that state is unreachable (seek/read keep
// mOffset <= mDataLength); the guard below turns the pathological wrap into
// a benign no-op instead of C-style undefined behavior.
func (mf *MemoryFile) Read(aDst []byte) uint32 {
	aBytes := uint32(len(aDst))
	if uint64(mf.mOffset)+uint64(aBytes) >= uint64(mf.mDataLength) {
		aBytes = mf.mDataLength - mf.mOffset
	}
	if aBytes > uint32(len(aDst)) {
		// Pathological wrapped case (unreachable via the public API).
		return 0
	}
	copy(aDst, mf.mDataPtr[mf.mOffset:mf.mOffset+aBytes])
	mf.mOffset += aBytes
	return aBytes
}

// Length mirrors MemoryFile::length().
func (mf *MemoryFile) Length() uint32 {
	return mf.mDataLength
}

// Seek mirrors MemoryFile::seek(int aOffset), including the C++ unsigned
// arithmetic: negative offsets wrap around the data length, and the clamp
// uses mDataLength - 1 (which wraps to 0xFFFFFFFF for an empty buffer,
// exactly as in C++).
func (mf *MemoryFile) Seek(aOffset int) {
	if aOffset >= 0 {
		mf.mOffset = uint32(aOffset)
	} else {
		mf.mOffset = mf.mDataLength + uint32(aOffset)
	}
	if mf.mOffset > mf.mDataLength-1 {
		mf.mOffset = mf.mDataLength - 1
	}
}

// Pos mirrors MemoryFile::pos().
func (mf *MemoryFile) Pos() uint32 {
	return mf.mOffset
}

// GetMemPtr mirrors MemoryFile::getMemPtr().
func (mf *MemoryFile) GetMemPtr() []byte {
	return mf.mDataPtr
}

// GetFilePtr mirrors the File base default (null).
func (mf *MemoryFile) GetFilePtr() *os.File {
	return nil
}

// Eof mirrors MemoryFile::eof().
func (mf *MemoryFile) Eof() int {
	if mf.mOffset >= mf.mDataLength {
		return 1
	}
	return 0
}
