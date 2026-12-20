// Command materialc builds a Kaiju mesh material file from a document.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/materialbuild"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("materialc", flag.ContinueOnError)
	var opt materialbuild.Options
	flags.StringVar(&opt.ID, "id", "", "stable project material identifier")
	flags.StringVar(&opt.IncludeDir, "include", "editor/editor_embedded_content/editor_content/renderer/src", "Kaiju shader include directory")
	flags.StringVar(&opt.Blend, "blend", "opaque", "opaque, masked, transparent or additive")
	flags.BoolVar(&opt.TwoSided, "two-sided", false, "draw both faces of the mesh")
	flags.BoolVar(&opt.PBR, "pbr", false, "apply engine PBR lighting")
	flags.BoolVar(&opt.ReceiverPlane, "receiver-plane", false, "correct shadow depth at each filter tap (opaque PBR only)")
	flags.BoolVar(&opt.CastShadows, "shadows", false, "build directional shadow variant")
	flags.BoolVar(&opt.Skinned, "skinned", false, "use a skinned mesh")
	flags.BoolVar(&opt.Picking, "picking", false, "build editor selection variant")
	cutoff := flags.Float64("cutoff", .5, "mask threshold")
	out := flags.String("out", "", "output .material path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || opt.ID == "" || !strings.EqualFold(filepath.Ext(*out), ".material") {
		return fmt.Errorf("usage: materialc -id ID -out output.material [options] document.json|stock-pbr|stock-unlit")
	}
	opt.AlphaCutoff = matrix.Float(*cutoff)
	var doc materials.Document
	switch input := flags.Arg(0); input {
	case "stock-pbr":
		doc = materials.StockPBR()
		opt.PBR = true
	case "stock-unlit":
		doc = materials.StockUnlit()
	default:
		src, err := os.ReadFile(input)
		if err != nil {
			return err
		}
		doc, err = materials.Decode(src)
		if err != nil {
			return err
		}
		if dest, err := os.Stat(*out); err == nil {
			info, err := os.Stat(input)
			if err != nil {
				return err
			}
			if os.SameFile(info, dest) {
				return fmt.Errorf("cannot replace the source document")
			}
		}
	}
	data, err := materialbuild.Build(ctx, doc, opt)
	if err != nil {
		return err
	}
	// Publish the complete package in one rename. A watcher must never
	// observe half the stages of a live reload.
	f, err := os.CreateTemp(filepath.Dir(*out), ".material-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), *out)
}
