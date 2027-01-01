package editor_workspace

import (
	"strings"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/localization"
)

// PackageReasons is shared by Content tooltips and the Settings review.
func PackageReasons(row *project.PackageInclusion) string {
	return LocalizedPackageReasons(row, nil)
}

func LocalizedPackageReasons(row *project.PackageInclusion, m *localization.Messages) string {
	var lines []string
	if row.Asset {
		lines = append(lines, m.Label("editor.settings.individual", "Individual asset rule"))
	}
	for _, dir := range row.Folders {
		lines = append(lines, m.Label("editor.settings.folder", "Folder")+": "+dir)
	}
	for _, pattern := range row.Expressions {
		lines = append(lines, m.Label("editor.settings.expression", "Expression")+": "+pattern)
	}
	if row.Export != "" {
		lines = append(lines, m.Label("editor.settings.exportGo", "Exposed to Go")+": "+row.Export)
	}
	if row.Stock {
		lines = append(lines, m.Label("editor.settings.stockAsset", "Stock engine asset"))
	}
	return strings.Join(lines, "\n")
}
