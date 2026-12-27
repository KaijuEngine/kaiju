/******************************************************************************/
/* launch_params.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine

import (
	"flag"
	"runtime"

	"kaijuengine.com/build"
)

var LaunchParams = LaunchParameters{}

type LaunchParameters struct {
	Generate        string
	SchemaOutput    string
	OpenProject     string
	NewProject      string
	UpgradeProject  string
	EngineProject   string
	EngineMode      string
	EnginePath      string
	EngineVersion   string
	ProjectName     string
	ProjectTemplate string
	IntegrationTest string
	Win32Test       bool
	StartStage      string
	Trace           bool
	RecordPGO       bool
	AutoTest        bool
	RenderThread    bool
}

func LoadLaunchParams() {
	flag.StringVar(&LaunchParams.Generate, "generate", "", "The generator to run: 'pluginapi' or 'schema' (debug builds)")
	flag.StringVar(&LaunchParams.SchemaOutput, "schema-output", "", "Write generated component schema JSON to this file instead of stdout")
	flag.StringVar(&LaunchParams.OpenProject, "openproject", "", "Open this project in the editor at startup")
	flag.StringVar(&LaunchParams.NewProject, "newproject", "", "Create a new blank project at the specified path")
	flag.StringVar(&LaunchParams.UpgradeProject, "upgradeproject", "", "Upgrade a project and refresh stock content")
	flag.StringVar(&LaunchParams.EngineProject, "engineproject", "", "Configure the engine of an existing project at this path")
	flag.StringVar(&LaunchParams.EngineMode, "enginemode", "", "Engine for -newproject or -engineproject (managed, embedded, custom)")
	flag.StringVar(&LaunchParams.EnginePath, "enginepath", "", "Custom checkout or module path, absolute or relative to the project")
	flag.StringVar(&LaunchParams.EngineVersion, "engineversion", "", "Managed SDK version to pin (defaults to this editor's SDK)")
	flag.StringVar(&LaunchParams.ProjectName, "projectname", "", "Name of the project to create (used with -newproject)")
	flag.StringVar(&LaunchParams.ProjectTemplate, "projecttemplate", "", "Path to a template zip to use (used with -newproject)")
	if runtime.GOOS == "windows" {
		flag.BoolVar(&LaunchParams.Win32Test, "win32test", false, "Run the standalone Win32 window and input test")
	}
	if build.Debug || build.RendererBenchmark {
		flag.StringVar(&LaunchParams.IntegrationTest, "integrationtest", "", "The name of an integration test that should be ran")
	}
	if build.Debug {
		flag.BoolVar(&LaunchParams.Trace, "trace", false, "If supplied, the entire run will be traced")
		flag.StringVar(&LaunchParams.StartStage, "startStage", "", "Used to force the build to start on a specific stage")
		flag.BoolVar(&LaunchParams.AutoTest, "autotest", false, "If supplied, runs automated integration tests and exits")
	}
	flag.BoolVar(&LaunchParams.RecordPGO, "record_pgo", false, "If supplied, a default.pgo will be captured for this run")
	flag.BoolVar(&LaunchParams.RenderThread, "renderthread", runtime.GOOS == "windows", "Run GPU rendering on a dedicated render thread when supported")
	flag.Parse()
}
