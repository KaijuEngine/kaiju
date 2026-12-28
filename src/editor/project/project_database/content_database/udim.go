// Copyright (c) 2015-present Brent Farris. MIT License.

package content_database

import (
	"crypto/sha256"
	"fmt"
	"image"
	"io/fs"
	"path"
	"strconv"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// UDIMLayout describes a set without merging or renaming the source files.
// Coordinates are conventional UV tiles, with 1001 at the lower left.
type UDIMLayout struct {
	Columns int   `json:"columns"`
	Rows    int   `json:"rows"`
	Width   int   `json:"width"`
	Height  int   `json:"height"`
	Tiles   []int `json:"tiles"`
}

type udimSet struct {
	UDIMLayout
	files  []string
	hashes []string
}

func (cc CachedContent) CanSetUDIM() bool {
	stem := strings.TrimSuffix(path.Base(cc.Path), path.Ext(cc.Path))
	return cc.CanSetVirtualTexture() && strings.HasSuffix(stem, ".1001") && len(stem) > len(".1001")
}

// UDIMInfo returns the active layout. Single-image assets have no tile set.
func (cc CachedContent) UDIMInfo(root *pfs.FileSystem) (*UDIMLayout, error) {
	if !strings.HasPrefix(cc.Config.VirtualTexture, "udim-") {
		return nil, nil
	}
	if cc.udim != nil {
		return cc.udim, nil
	}
	set, err := readUDIM(root, cc)
	if err != nil {
		return nil, err
	}
	return &set.UDIMLayout, nil
}

func readUDIM(root *pfs.FileSystem, cc CachedContent) (udimSet, error) {
	var set udimSet
	if !cc.CanSetUDIM() {
		return set, fmt.Errorf("select a <name>.1001.<extension> source for a UDIM set")
	}
	if err := ValidateSourcePath(root, cc.Path); err != nil {
		return set, err
	}
	dir, ext := path.Dir(cc.Path), path.Ext(cc.Path)
	prefix := strings.TrimSuffix(path.Base(cc.Path), "1001"+ext)
	files, err := fs.ReadDir(root.Root.FS(), dir)
	if err != nil {
		return set, err
	}
	for _, file := range files {
		name := file.Name()
		if file.IsDir() || len(name) != len(prefix)+4+len(ext) || !strings.HasPrefix(name, prefix) || !strings.EqualFold(path.Ext(name), ext) {
			continue
		}
		number, err := strconv.Atoi(name[len(prefix) : len(prefix)+4])
		if err != nil || number < 1001 {
			continue
		}
		if n := len(set.Tiles); n > 0 && set.Tiles[n-1] == number {
			return set, fmt.Errorf("duplicate UDIM tile %d for %s", number, cc.Path)
		}
		src := path.Join(dir, name)
		if err := ValidateSourcePath(root, src); err != nil {
			return set, err
		}
		w, h, err := virtualImageDimensions(root, src)
		if err != nil {
			return set, err
		}
		set.Width = max(set.Width, w)
		set.Height = max(set.Height, h)
		set.Columns = max(set.Columns, (number-1001)%10+1)
		set.Rows = max(set.Rows, (number-1001)/10+1)
		set.Tiles = append(set.Tiles, number)
		set.files = append(set.files, src)
	}
	if len(set.files) == 0 || set.files[0] != cc.Path {
		return set, fmt.Errorf("missing UDIM base tile %s", cc.Path)
	}
	if set.Width > 65536/set.Columns || set.Height > 65536/set.Rows {
		return set, fmt.Errorf("UDIM set %s exceeds the 65536 texel limit on one axis", cc.Path)
	}
	set.Width *= set.Columns
	set.Height *= set.Rows
	return set, nil
}

func (s *udimSet) fingerprint(root *pfs.FileSystem, base string) (string, error) {
	h := sha256.New()
	for i, name := range s.files {
		hash := base
		if i > 0 {
			fp, err := fingerprintFile(root, name, fingerprint{})
			if err != nil {
				return "", err
			}
			hash = fp.Hash
		}
		fmt.Fprintf(h, "%04d:%s\n", s.Tiles[i], hash)
		s.hashes = append(s.hashes, hash)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (s *udimSet) encode(root *pfs.FileSystem, mode vt.Encoding) ([]byte, error) {
	images := make(map[int]*image.NRGBA, len(s.files))
	for i, name := range s.files {
		img, err := readVirtualImage(root, name, s.hashes[i])
		if err != nil {
			return nil, err
		}
		images[s.Tiles[i]] = img
	}
	return vt.EncodeUDIM(images, mode)
}
