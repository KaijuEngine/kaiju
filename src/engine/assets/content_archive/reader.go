package content_archive

import (
	"fmt"
	"io"
	"os"
)

// OpenAssetReader exposes one entry for formats with their own block
// checksums. A range read cannot check the archive's whole-file CRC.
// For complete payloads callers should continue to use Read.
func (a *Archive) OpenAssetReader(name string) (io.ReaderAt, int64, error) {
	entry, ok := a.assets[name]
	if !ok {
		return nil, 0, fmt.Errorf("asset %q not found", name)
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.source == nil {
		return nil, 0, os.ErrClosed
	}
	return entryReader{a, entry}, int64(entry.Size), nil
}

type entryReader struct {
	archive *Archive
	asset   Asset
}

func (r entryReader) ReadAt(dst []byte, offset int64) (int, error) {
	a := r.archive
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.source == nil {
		return 0, os.ErrClosed
	}
	if offset < 0 {
		return 0, os.ErrInvalid
	}
	if len(dst) == 0 {
		return 0, nil
	}
	remaining := int64(r.asset.Size) - offset
	if remaining <= 0 {
		return 0, io.EOF
	}
	clipped := int64(len(dst)) > remaining
	if clipped {
		dst = dst[:remaining]
	}
	n, err := a.source.ReadAt(dst, int64(r.asset.Offset)+offset)
	if length := len(a.obfKey); length > 0 {
		j := int(offset % int64(length))
		for i := range n {
			dst[i] ^= a.obfKey[j]
			j++
			if j == length {
				j = 0
			}
		}
	}
	if err == nil && clipped {
		err = io.EOF
	}
	return n, err
}
