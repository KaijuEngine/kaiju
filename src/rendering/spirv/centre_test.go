// Copyright (c) 2015-present Brent Farris. MIT License.
package spirv

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCentreModule(t *testing.T) {
	path := os.Getenv("KAIJU_GI_CENTRE_MODULE")
	if path == "" {
		t.Skip("requires stock centre program")
	}
	stock, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	checkReuse(t, stock, Fragment, false, 0, 1, 2, 3, 8, 12, 13, 14)
}

func TestCentrePrograms(t *testing.T) {
	root := os.Getenv("KAIJU_GI_CENTRE_PROJECT")
	if root == "" {
		t.Skip("requires cooked centre player")
	}
	stock, err := os.ReadFile(filepath.Join(root, "database/stock/pbr_opaque.frag.spv"))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("stock", func(t *testing.T) { checkReuse(t, stock, Fragment, false, 0, 1, 2, 3, 8, 12, 13, 14) })
	count := 0
	err = filepath.WalkDir(filepath.Join(root, "Content"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".material" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var shader struct {
			Program struct{ Surface struct{ Fragment []byte } }
		}
		if err = json.Unmarshal(data, &shader); err != nil {
			return err
		}
		count++
		t.Run(d.Name(), func(t *testing.T) {
			p := shader.Program.Surface.Fragment
			if w, ok := FragmentOutputW(p, 1); !ok || w != 0x40000000 {
				t.Errorf("invalid selection %x %v", w, ok)
			}
			if _, ok := ReuseBindings(p, Fragment); !ok {
				t.Error("invalid reuse")
			}
		})
		return nil
	})
	if err != nil || count == 0 {
		t.Fatal(count, err)
	}
}
