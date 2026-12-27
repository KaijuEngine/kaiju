package content_database

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// RVT files are both editable sources and runtime configuration. Volume
// data belongs to the Stage. Only explicitly baked low mips are archived.
type RVT struct{}

func init()                    { addCategory(RVT{}) }
func (RVT) TypeName() string   { return "RVT" }
func (RVT) ExtNames() []string { return []string{".rvt"} }

func validateRVT(data []byte) error {
	_, err := vt.DecodeAsset(data)
	return err
}

// Key the optional bake by stable Content identity, independent of the
// source filename. Asset IDs never become filesystem path components.
func RVTBakePath(id string) string {
	return fmt.Sprintf("database/rvt/%x.mips", sha256.Sum256([]byte(id)))
}

func ReadRVTBake(root *pfs.FileSystem, id string) ([]byte, error) {
	raw, err := root.ReadFile(RVTBakePath(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}

func WriteRVTBake(root *pfs.FileSystem, id string, raw []byte) error {
	if id == "" {
		return errors.New("choose a saved RVT asset")
	}
	path := RVTBakePath(id)
	if raw == nil {
		err := root.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if _, err := terrainvt.BakeInfo(raw); err != nil {
		return err
	}
	return atomicWrite(root, path, raw)
}

// Both the debug index and release archive reject malformed products.
// The runtime checks the volume and writer fingerprint before sampling.
func PackageRVTBake(root *pfs.FileSystem, id string) ([]byte, error) {
	raw, err := ReadRVTBake(root, id)
	if err == nil && raw != nil {
		_, err = terrainvt.BakeInfo(raw)
	}
	if err != nil {
		return nil, fmt.Errorf("RVT %q low mips: %w (rebuild or clear the bake)", id, err)
	}
	return raw, nil
}

func (RVT) Import(src string, _ *pfs.FileSystem) (ProcessedImport, error) {
	result, err := pathToTextData(src)
	if err == nil {
		err = validateRVT(result.Variants[0].Data)
	}
	return result, err
}
