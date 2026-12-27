package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type config struct {
	command, suite, out, caseID, backend, browser, candidate string
	record, approve, noBuild, grayscaleText                  bool
	pair                                                     bool
	maxFrames                                                int
}

func parseConfig(args []string) (config, error) {
	c := config{}
	if len(args) == 0 {
		return c, fmt.Errorf("command required: audit|build|reference|capture|compare|review|run|bench")
	}
	c.command = args[0]
	switch c.command {
	case "audit", "build", "reference", "capture", "compare", "review", "run", "bench":
	default:
		return c, fmt.Errorf("unknown command %q", c.command)
	}
	f := flag.NewFlagSet(c.command, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&c.suite, "suite", "integration_testing/html/nes/manifest.json", "suite manifest path or all")
	out := "../.cache/uiconform/nes"
	if root := os.Getenv("KAIJU_ENGINE_CACHE"); root != "" {
		out = filepath.Join(root, "uiconform", "nes")
	}
	f.StringVar(&c.out, "out", out, "output directory")
	f.StringVar(&c.caseID, "case", "", "case ID, default all")
	f.StringVar(&c.backend, "backend", "vulkan", "vulkan")
	f.StringVar(&c.browser, "browser", "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe", "installed browser")
	f.StringVar(&c.candidate, "candidate", "", "candidate SHA256")
	f.BoolVar(&c.record, "record", false, "record browser candidates, never approval")
	f.BoolVar(&c.pair, "pair", false, "compare captured browser and engine outputs directly, independently of approved baselines")
	f.BoolVar(&c.grayscaleText, "grayscale-text", false, "capture a browser reference with LCD subpixel text disabled")
	f.BoolVar(&c.approve, "approve", false, "explicitly approve selected browser candidate")
	f.BoolVar(&c.noBuild, "no-build", false, "validate and reuse recorded build")
	f.IntVar(&c.maxFrames, "max-frames", 120, "native readiness frame limit")
	if e := f.Parse(args[1:]); e != nil {
		return c, e
	}
	if f.NArg() != 0 {
		return c, fmt.Errorf("unexpected positional arguments")
	}
	if c.backend != "vulkan" {
		return c, fmt.Errorf("unknown backend")
	}
	if c.maxFrames < 3 {
		return c, fmt.Errorf("max-frames must be at least 3")
	}
	if (c.record || c.approve) && c.command != "reference" {
		return c, fmt.Errorf("only reference may write candidates or approvals")
	}
	if c.record && c.approve {
		return c, fmt.Errorf("record and approve are separate operations")
	}
	if c.grayscaleText && !c.record {
		return c, fmt.Errorf("--grayscale-text requires reference --record")
	}
	if c.pair && c.command != "compare" {
		return c, fmt.Errorf("--pair requires compare")
	}
	if c.approve && (c.caseID == "" || c.candidate == "") {
		return c, fmt.Errorf("approval requires --case and --candidate SHA256")
	}
	return c, nil
}
