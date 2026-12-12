/******************************************************************************/
/* project_file_system_folders.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project_file_system

import (
	"path/filepath"
)

type ContentPath string

const (
	DatabaseFolder = "database"
	ContentFolder  = "Content"

	SrcFolder         = "database/src"
	StockFolder       = "database/stock"
	DebugFolder       = ".kaiju/debug"
	ProjectConfigFile = "database/project.json"
	EditorCache       = ".kaiju"
)

const (
	EditorCacheContentPreviews = EditorCache + "/previews"
)

const (
	SrcFontFolder    = SrcFolder + "/font"
	SrcCharsetFolder = SrcFolder + "/font/charset"
	SrcPluginFolder  = SrcFolder + "/plugin"
	SrcRenderFolder  = SrcFolder + "/render"
	SrcShaderFolder  = SrcFolder + "/render/shader"
)

const (
	KaijuSrcFolder            = "kaiju"
	ProjectCodeFolder         = "src"
	ProjectFileTemplates      = KaijuSrcFolder + "/file_templates"
	ProjectCodeGameHostFolder = ProjectCodeFolder + "/game_host"
	ProjectBuildFolder        = "build"
	ProjectBuildAndroidFolder = ProjectBuildFolder + "/android"
	ProjectVSCodeFolder       = ".vscode"
	ProjectLaunchJsonFile     = ".vscode/launch.json"
	ProjectCodeMain           = ProjectCodeFolder + "/main.go"
	ProjectCodeGame           = ProjectCodeFolder + "/game.go"
	ProjectModFile            = ProjectCodeFolder + "/go.mod"
	ProjectCodeGameHost       = ProjectCodeGameHostFolder + "/game_host.go"
	ProjectWorkFile           = "go.work"
	ProjectGitignoreFile      = ".gitignore"
	ProjectCodeGameTitle      = KaijuSrcFolder + "/build/title.go"
	EntityDataBindingInit     = ProjectCodeFolder + "/entity_data_binding_init.go"
)

func AsContentPath(path string) ContentPath {
	return ContentPath(filepath.ToSlash(path))
}

func (p ContentPath) String() string { return string(p) }
