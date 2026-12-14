// Command vfxcheck compiles .vfx sources without a project or graphics device.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"kaijuengine.com/vfx"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("vfxcheck", flag.ContinueOnError)
	flags.SetOutput(stderr)
	expand := flags.Bool("expand", false, "print a standalone effect with recipes expanded (one file)")
	platform := flags.String("platform", "", "print one editable .vfx variant for desktop, handheld or mobile")
	asJSON := flags.Bool("json", false, "print one JSON report per valid file")
	library := flags.Bool("library", false, "check all embedded effects or the specified preset IDs instead of files")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: vfxcheck [-json | -expand | -platform NAME] FILE.vfx ... | vfxcheck -library [-json | -expand | -platform NAME] [ID ...]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil {
		return 2
	}
	paths := flags.Args()
	if *library && len(paths) == 0 {
		for _, p := range vfx.Library() {
			paths = append(paths, p.ID)
		}
	}
	if len(paths) == 0 || (*expand && (len(paths) != 1 || *asJSON)) || (*platform != "" && (len(paths) != 1 || *asJSON || *expand)) {
		flags.Usage()
		return 2
	}
	status := 0
	read := os.ReadFile
	if *library {
		read = vfx.PresetSource
	}
	for _, path := range paths {
		data, err := read(path)
		if err == nil && *platform != "" {
			data, err = vfx.BakePlatform(data, *platform)
			if err == nil {
				_, err = out.Write(data)
			}
		} else if err == nil {
			err = check(out, path, data, *expand, *asJSON)
		}
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", path, err)
			status = 1
		}
	}
	return status
}

func check(out io.Writer, path string, data []byte, expand, asJSON bool) error {
	if expand {
		e, err := vfx.Decode(data)
		if err != nil {
			return err
		}
		expanded, err := e.Encode()
		if err != nil {
			return err
		}
		_, err = out.Write(append(expanded, '\n'))
		return err
	}
	report, err := vfx.Validate(data)
	if err != nil {
		return err
	}
	if asJSON {
		return json.NewEncoder(out).Encode(struct {
			File string `json:"file"`
			vfx.Report
		}{path, report})
	}
	fmt.Fprintf(out, "%s: %s, %d layers, %d particle slots, %d render slots including strips\n", path, report.Name, len(report.Layers), report.Capacity, report.RenderCapacity)
	for _, p := range report.Parameters {
		switch p.Type {
		case "float":
			fmt.Fprintf(out, "  float %q = %g [%g, %g]\n", p.Name, p.Default, p.Min, p.Max)
		case "color":
			fmt.Fprintf(out, "  color %q = %s\n", p.Name, p.Color.Hex())
		case "vector":
			fmt.Fprintf(out, "  vector %q = %v\n", p.Name, p.Vector)
		}
	}
	for _, l := range report.Layers {
		if l.EventBudget > 0 {
			fmt.Fprintf(out, "  %q allows up to %d event births per tick beyond scheduled emission\n", l.Name, l.EventBudget)
		}
		if l.RatePerUnit > 0 {
			fmt.Fprintf(out, "  %q adds %g births per unit of travel beyond the scheduled peak of %d\n", l.Name, l.RatePerUnit, l.Peak)
		}
		if l.Peak > uint64(l.Capacity) {
			fmt.Fprintf(out, "  %q may drop births: capacity %d, estimated peak %d\n", l.Name, l.Capacity, l.Peak)
		}
	}
	return nil
}
