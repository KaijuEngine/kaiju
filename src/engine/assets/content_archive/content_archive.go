/******************************************************************************/
/* content_archive.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_archive

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"sync"

	"kaijuengine.com/platform/profiler/tracing"
)

// Asset holds metadata.
type Asset struct {
	Name   string
	Offset uint64
	Size   uint32
	CRC    uint32 // CRC32 of original (deobf) data.
	Data   []byte // Used only by the packer.
}

// For file-backed data, Archive retains only the immutable index. ReaderAt lets
// concurrent asset loads access disjoint payloads without a shared cursor.
type Archive struct {
	mu     sync.RWMutex
	source io.ReaderAt
	assets map[string]Asset
	obfKey []byte
}

func OpenArchiveFile(path string, key []byte) (*Archive, error) {
	defer tracing.NewRegion("content_archive.OpenArchiveFile").End()
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	archive, err := openArchive(file, info.Size(), key)
	if err != nil {
		file.Close()
	}
	return archive, err
}

type archiveSection struct {
	*io.SectionReader
	io.Closer
}

// OpenArchiveSection takes ownership of file, including on failure.
// Only the selected asset in a larger container is visible to the archive.
func OpenArchiveSection(file *os.File, start, size int64, key []byte) (*Archive, error) {
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if start < 0 || size < 0 || start > info.Size() || size > info.Size()-start {
		file.Close()
		return nil, errors.New("invalid content archive section")
	}
	source := archiveSection{io.NewSectionReader(file, start, size), file}
	a, err := openArchive(source, size, key)
	if err != nil {
		file.Close()
	}
	return a, err
}

func OpenArchiveFromBytes(data []byte, key []byte) (*Archive, error) {
	defer tracing.NewRegion("content_archive.OpenArchiveFromBytes").End()
	return openArchive(bytes.NewReader(data), int64(len(data)), key)
}

func openArchive(source io.ReaderAt, size int64, key []byte) (*Archive, error) {
	var header [18]byte
	if _, err := source.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	if !bytes.Equal(header[:4], title()) || binary.LittleEndian.Uint16(header[4:]) != 1 {
		return nil, errors.New("invalid content archive")
	}
	numFiles := binary.LittleEndian.Uint32(header[6:])
	indexSize := binary.LittleEndian.Uint64(header[10:])
	if size < int64(len(header)) || indexSize > uint64(size)-uint64(len(header)) || uint64(numFiles)*17 > indexSize {
		return nil, errors.New("invalid content archive index size")
	}
	arc := &Archive{
		source: source,
		assets: make(map[string]Asset),
		obfKey: key,
	}
	index := bufio.NewReader(io.NewSectionReader(source, int64(len(header)), int64(indexSize)))
	dataStart := uint64(len(header)) + indexSize
	var entry [16]byte
	for i := range numFiles {
		name, err := index.ReadString(0)
		if err != nil {
			return nil, fmt.Errorf("bad name at file %d: %w", i, err)
		}
		if _, err := io.ReadFull(index, entry[:]); err != nil {
			return nil, fmt.Errorf("bad index at file %d: %w", i, err)
		}
		a := Asset{
			Name:   name[:len(name)-1],
			Offset: binary.LittleEndian.Uint64(entry[:]),
			Size:   binary.LittleEndian.Uint32(entry[8:]),
			CRC:    binary.LittleEndian.Uint32(entry[12:]),
		}
		if a.Offset < dataStart || a.Offset > uint64(size) || uint64(a.Size) > uint64(size)-a.Offset || int(a.Size) < 0 {
			return nil, fmt.Errorf("invalid data range for asset %q", a.Name)
		}
		arc.assets[a.Name] = a
	}
	return arc, nil
}

// Close releases the file or in-memory source after in-flight reads finish.
func (a *Archive) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	source := a.source
	a.source = nil
	if file, ok := source.(io.Closer); ok {
		return file.Close()
	}
	return nil
}

func (a *Archive) Exists(name string) bool {
	_, ok := a.assets[name]
	return ok
}

func (a *Archive) Read(name string) ([]byte, error) {
	defer tracing.NewRegion("content_archive.Read").End()
	asset, ok := a.assets[name]
	if !ok {
		return nil, fmt.Errorf("asset %q not found", name)
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.source == nil {
		return nil, os.ErrClosed
	}
	deobfData := make([]byte, asset.Size)
	if len(deobfData) != 0 {
		if _, err := a.source.ReadAt(deobfData, int64(asset.Offset)); err != nil {
			return nil, fmt.Errorf("reading asset %q: %w", name, err)
		}
	}
	keyLen := len(a.obfKey)
	if keyLen > 0 {
		for i, b := range deobfData {
			deobfData[i] = b ^ a.obfKey[i%keyLen]
		}
	}
	computedCRC := crc32.ChecksumIEEE(deobfData)
	if computedCRC != asset.CRC {
		return nil, fmt.Errorf("CRC mismatch for %s (expected %08x, got %08x)", name, asset.CRC, computedCRC)
	}
	return deobfData, nil
}
