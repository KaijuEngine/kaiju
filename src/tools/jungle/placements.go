package jungle

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/matrix"
)

// Models streams just one prototype's transforms in placement order without
// retaining the full interchange or allocating entities for the other meshes.
func (s *Scene) Models(id int) ([]matrix.Mat4, error) {
	if id < 0 || id >= len(s.Meshes) {
		return nil, fmt.Errorf("invalid prototype %d", id)
	}
	f, err := os.Open(filepath.Join(s.root, "instances.bin"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	models := make([]matrix.Mat4, 0, s.Meshes[id].Placements)
	const record = 52
	buf := make([]byte, record*8192)
	for i := 0; i < s.Totals.Instances; {
		n := min(len(buf)/record, s.Totals.Instances-i)
		if _, err := f.ReadAt(buf[:n*record], int64(i)*record); err != nil {
			return nil, err
		}
		for j := range n {
			b := buf[j*record:]
			if binary.LittleEndian.Uint32(b) == uint32(id) {
				models = append(models, model(b[4:]))
			}
		}
		i += n
	}
	if len(models) != s.Meshes[id].Placements {
		return nil, fmt.Errorf("bad placement count for %s", s.Meshes[id].Name)
	}
	return models, nil
}
