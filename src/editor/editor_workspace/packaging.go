package editor_workspace

import (
	"strings"

	"kaijuengine.com/editor/project"
)

// PackageReasons is shared by Content tooltips and the Settings review.
func PackageReasons(row *project.PackageInclusion) string {
	var lines []string
	if row.Asset {
		lines = append(lines, "Individual asset rule")
	}
	for _, dir := range row.Folders {
		lines = append(lines, "Folder: "+dir)
	}
	for _, pattern := range row.Expressions {
		lines = append(lines, "Expression: "+pattern)
	}
	if row.Export != "" {
		lines = append(lines, "Exposed to Go: "+row.Export)
	}
	if row.Stock {
		lines = append(lines, "Stock engine asset")
	}
	return strings.Join(lines, "\n")
}
