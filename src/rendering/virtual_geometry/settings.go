package virtual_geometry

import "kaijuengine.com/matrix"

// SettingsKey is the project-wide runtime policy in a packaged game.
const SettingsKey = ".virtualized-geometry"

type Settings struct {
	Enabled          bool
	MinimumTriangles int
	PixelError       matrix.Float
	MemoryBudgetMiB  int
	UploadBudgetMiB  int
}

func DefaultSettings() Settings {
	return Settings{Enabled: true, MinimumTriangles: 8192, PixelError: 1, MemoryBudgetMiB: 128, UploadBudgetMiB: 2}
}

func (s Settings) Normalized() Settings {
	d := DefaultSettings()
	if s.MinimumTriangles < 1 {
		s.MinimumTriangles = d.MinimumTriangles
	}
	if s.PixelError <= 0 || matrix.IsNaN(s.PixelError) || matrix.IsInf(s.PixelError, 0) {
		s.PixelError = d.PixelError
	}
	if s.MemoryBudgetMiB < 1 {
		s.MemoryBudgetMiB = d.MemoryBudgetMiB
	}
	if s.UploadBudgetMiB < 1 {
		s.UploadBudgetMiB = d.UploadBudgetMiB
	}
	s.MemoryBudgetMiB = min(s.MemoryBudgetMiB, 1024)
	s.UploadBudgetMiB = min(s.UploadBudgetMiB, s.MemoryBudgetMiB)
	return s
}

// Eligible controls cooking. Material and vertex compatibility are checked separately.
func (s Settings) Eligible(mode string, triangles int) bool {
	switch mode {
	case "Enabled":
		return triangles > 0
	case "Disabled":
		return false
	default:
		return s.Enabled && triangles >= s.Normalized().MinimumTriangles
	}
}
