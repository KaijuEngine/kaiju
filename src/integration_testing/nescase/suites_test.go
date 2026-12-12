package nescase

import (
	"path/filepath"
	"testing"
)

func TestShippedSuites(t *testing.T) {
	seen := make(map[string]string)
	for suite, count := range map[string]int{
		"nes/manifest.json": 71,
		"css-motion.json":   3,
		"formant.json":      20,
		"night_shift.json":  15,
		"tide_station.json": 2,
	} {
		m, err := Load(filepath.Join("../html", suite))
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Cases) != count {
			t.Errorf("%s has %d cases, want %d", suite, len(m.Cases), count)
		}
		if _, err := m.VerifyInputs("../.."); err != nil {
			t.Fatal(err)
		}
		for _, c := range m.Cases {
			if previous, ok := seen[c.ID]; ok {
				t.Errorf("%s and %s share output directory %s", previous, suite, c.ID)
			}
			seen[c.ID] = suite
			if err := NativeSupport(c); err != nil {
				t.Errorf("%s: %v", c.ID, err)
			}
		}
	}
}
