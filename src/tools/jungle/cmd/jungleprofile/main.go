// Command jungleprofile runs or summarizes the Jungle Ruins GPU sweeps.
// Run from src. Launches require KAIJU_JUNGLE pointing to the extracted scene.
package main

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
)

const uhd = "3840x2160"

var sizes = []string{"1280x720", "1920x1080", "2560x1440", uhd}
var foliageProbes = []string{"control", "coverage", "material", "coarse"}
var geometryBuilds = []string{"control", "tiny", "discard", "skip", "cut", "attrib", "cutattrib"}
var geometryProbes = []string{"control", "cut", "tiny", "discard", "skip"}

type job struct{ size, probe, trial string }

func (j job) stats() bool { return j.trial == "stats" }
func (j job) name() string {
	if j.probe == "base" || j.probe == "spatial" {
		return j.probe + "-" + j.trial
	}
	if j.probe == "" {
		return j.size + "-" + j.trial
	}
	return j.size + "-" + j.probe + "-" + j.trial
}

// Counter collection perturbs frame times. Rotate timed rounds separately.
func jobs(mode string) []job {
	var result []job
	add := func(size, trial string, names ...string) {
		for _, name := range names {
			result = append(result, job{size, name, trial})
		}
	}
	reverse := func(s []string) []string { r := slices.Clone(s); slices.Reverse(r); return r }
	switch mode {
	case "resolutions":
		for _, round := range []struct {
			trial string
			sizes []string
		}{
			{"r1", sizes}, {"stats", reverse(sizes)}, {"r2", reverse(sizes)}, {"r3", []string{sizes[1], uhd, sizes[0], sizes[2]}},
		} {
			for _, size := range round.sizes {
				add(size, round.trial, "")
			}
		}
	case "foliage":
		add(uhd, "r1", foliageProbes...)
		add(uhd, "r2", reverse(foliageProbes)...)
		add(uhd, "r3", "material", "control", "coarse", "coverage")
		for _, size := range sizes {
			add(size, "stats", "control")
		}
		add(uhd, "stats", foliageProbes[1:]...)
	case "geometry":
		add(uhd, "stats", geometryBuilds...)
		add(uhd, "r1", geometryProbes...)
		add(uhd, "r2", reverse(geometryProbes)...)
		add(uhd, "r3", "control", "cut")
	case "spatial":
		add(uhd, "stats", "base", "spatial")
		add(uhd, "r1", "base", "spatial")
		add(uhd, "r2", "spatial", "base")
		add(uhd, "r3", "base", "spatial")
	}
	return result
}

type launchInfo struct {
	ExeSHA256    string            `json:"exeSHA256"`
	ShaderSHA256 string            `json:"shaderSHA256,omitempty"`
	Settings     map[string]string `json:"settings"`
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0644)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func digest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func main() {
	log.SetFlags(0)
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "From src: jungleprofile <resolutions|foliage|geometry> [-run] [-exe path] [-out csv-dir] directory\n          jungleprofile spatial [-run -baseline dir -exe path] [-out csv-dir] directory\n          jungleprofile <shaders|build> directory")
		flag.PrintDefaults()
	}
	run := flag.Bool("run", false, "launch a fresh sweep before summarizing")
	exe := flag.String("exe", "../kaijuengine.com.exe", "engine executable for resolutions, foliage or spatial candidate")
	baseline := flag.String("baseline", "", "spatial baseline directory with kaijuengine.com.exe and matching src/editor content")
	out := flag.String("out", "", "directory for summary CSVs (defaults to sweep directory)")
	if len(os.Args) < 2 {
		flag.Usage()
		os.Exit(2)
	}
	mode := os.Args[1]
	if mode == "-h" || mode == "--help" {
		flag.Usage()
		return
	}
	if err := flag.CommandLine.Parse(os.Args[2:]); err != nil {
		log.Fatal(err)
	}
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	src, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	root, err := filepath.Abs(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	switch mode {
	case "shaders":
		err = compileShaders(src, root)
	case "build":
		err = buildGeometry(src, root, (*exec.Cmd).Run)
	case "resolutions", "foliage", "geometry", "spatial":
		if mode == "spatial" && *run && *baseline == "" {
			log.Fatal("spatial -run requires -baseline DIR")
		}
		if *run {
			err = launch(mode, src, root, *exe, *baseline)
		}
		if *out == "" {
			*out = root
		}
		if err == nil {
			err = summarize(mode, src, root, *out)
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// Embedded editor builds would silently ignore every shader substitution.
func requireRawSource(exe string) error {
	info, err := buildinfo.ReadFile(exe)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(info.Settings, func(s debug.BuildSetting) bool {
		return s.Key == "-tags" && slices.Contains(strings.Split(s.Value, ","), "rawsrc")
	}) {
		return fmt.Errorf("%s: build with -tags=debug,editor,filedrop,rawsrc", exe)
	}
	return nil
}

func prepareFoliage(src, root, exe string) error {
	if err := requireRawSource(exe); err != nil {
		return err
	}
	probes := filepath.Join(root, "probe-check")
	if err := compileShaders(src, probes); err != nil {
		return err
	}
	for _, name := range foliageProbes {
		dst := filepath.Join(root, name, "src", content)
		if err := os.CopyFS(dst, os.DirFS(filepath.Join(src, content))); err != nil {
			return err
		}
		b, err := os.ReadFile(filepath.Join(probes, name+".spv"))
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(dst, maskedSPV), b, 0644); err != nil {
			return err
		}
	}
	return nil
}

func launch(mode, src, root, candidate, baseline string) error {
	data := os.Getenv("KAIJU_JUNGLE")
	if data == "" {
		return fmt.Errorf("set KAIJU_JUNGLE to the extracted scene")
	}
	data, err := filepath.Abs(data)
	if err != nil {
		return err
	}
	if _, err = os.Stat(filepath.Join(data, "scene.json")); err != nil {
		return err
	}
	candidate, err = filepath.Abs(candidate)
	if err != nil {
		return err
	}
	if mode != "geometry" {
		if _, err = os.Stat(candidate); err != nil {
			return err
		}
	}
	protected := []string{src}
	if mode == "spatial" {
		baseline, err = filepath.Abs(baseline)
		if err != nil {
			return err
		}
		protected = append(protected, filepath.Join(baseline, "src"))
	}
	if err = freshDir(root, protected...); err != nil {
		return err
	}
	if mode == "geometry" {
		err = buildGeometry(src, filepath.Join(root, "build"), (*exec.Cmd).Run)
	}
	if mode == "foliage" {
		err = prepareFoliage(src, root, candidate)
	}
	if mode == "spatial" {
		err = prepareSpatial(src, root, candidate, baseline)
	}
	if err != nil {
		return err
	}
	for _, j := range jobs(mode) {
		exe := candidate
		cwd := filepath.Dir(src)
		info := launchInfo{Settings: map[string]string{
			"KAIJU_JUNGLE": data, "KAIJU_JUNGLE_OUTPUT": root, "KAIJU_JUNGLE_RESOLUTION": j.size,
			"KAIJU_HIZ_CURRENT": "adaptive", "KAIJU_JUNGLE_REQUIRE_ZERO": "1", "KAIJU_VULKAN_VALIDATION": "0",
			"KAIJU_GPU_STATS": "0", "KAIJU_TRAVERSAL_POOL_MIB": "32", "KAIJU_TRAVERSAL_UPLOAD_MIB": "4",
		}}
		if j.stats() {
			info.Settings["KAIJU_GPU_STATS"] = "1"
		}
		if mode == "geometry" {
			exe = filepath.Join(root, "build", j.probe+".exe")
		}
		if mode == "spatial" {
			cwd = filepath.Join(root, j.probe)
			if j.probe == "base" {
				exe = filepath.Join(baseline, "kaijuengine.com.exe")
			}
		}
		if mode == "foliage" {
			cwd = filepath.Join(root, j.probe)
			info.ShaderSHA256, err = digest(filepath.Join(cwd, "src", content, maskedSPV))
			if err != nil {
				return err
			}
		}
		info.ExeSHA256, err = digest(exe)
		if err != nil {
			return err
		}
		for attempt := 1; attempt <= 3; attempt++ {
			dir := filepath.Join(root, j.name())
			fmt.Println("Running", j.name())
			if err := runTraversal(j, root, dir, cwd, exe, info); err != nil {
				return err
			}
			r, err := readReport(dir, j)
			if err != nil {
				return err
			}
			if mode != "foliage" || !j.stats() || attempt == 3 {
				break
			}
			missing, err := missingSamples(r, true)
			if err != nil {
				return err
			}
			if len(missing) == 0 {
				break
			}
			log.Printf("%s missing masked samples at %v, retaining capture and retrying", dir, missing)
			if err = os.Rename(dir, filepath.Join(root, fmt.Sprintf("rejected-%d-%s", attempt, j.name()))); err != nil {
				return err
			}
		}
	}
	return nil
}

func runTraversal(j job, root, dir, cwd, exe string, info launchInfo) error {
	if err := os.Mkdir(dir, 0755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "launch.json"), info); err != nil {
		return err
	}
	path := filepath.Join(dir, "run.log")
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "-integrationtest=jungle-traversal")
	cmd.Dir, cmd.Stdout, cmd.Stderr = cwd, f, f
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(strings.ToUpper(v), "KAIJU_") })
	for k, v := range info.Settings {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	hideWindow(cmd)
	err = cmd.Run()
	closeErr := f.Close()
	if err != nil {
		return fmt.Errorf("%s: %w (see %s)", j.name(), err, path)
	}
	if closeErr != nil {
		return closeErr
	}
	// Keep only the converted texture cache shared across processes.
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "traversal-") || e.Name() == "camera-geometry.json" {
			if err := os.Rename(filepath.Join(root, e.Name()), filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
