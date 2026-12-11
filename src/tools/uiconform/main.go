package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"kaijuengine.com/integration_testing/nescase"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	c, e := parseConfig(os.Args[1:])
	if e == nil {
		e = execute(c)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func jsonWrite(p string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(p, append(b, '\n'), 0644)
}
func hashFile(p string) (string, error) {
	b, e := os.ReadFile(p)
	if e != nil {
		return "", e
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), nil
}
func jsonRead(p string, v any) error {
	b, e := os.ReadFile(p)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func sourceHashes() (map[string]string, error) {
	h := map[string]string{}
	e := filepath.WalkDir(".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if d.Name() == ".cache" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(p)
		if p == "go.mod" || p == "go.sum" || ext == ".mjs" || ext == ".go" || ext == ".c" || ext == ".h" || ext == ".spv" || ext == ".css" || strings.HasPrefix(filepath.ToSlash(p), "editor/editor_embedded_content/editor_content/fonts/") || strings.HasPrefix(filepath.ToSlash(p), "integration_testing/html/") {
			if strings.Contains(filepath.ToSlash(p), "/references/") {
				return nil
			}
			v, e := hashFile(p)
			if e != nil {
				return e
			}
			h[filepath.ToSlash(p)] = v
		}
		return nil
	})
	return h, e
}
func build(c config) error {
	exe := buildExecutable(c)
	if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-tags", "debug,editor,filedrop,rawsrc,uiconform", "-o", exe, ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	before, e := sourceHashes()
	if e != nil {
		return e
	}
	if e = cmd.Run(); e != nil {
		return e
	}
	after, e := sourceHashes()
	if e != nil {
		return e
	}
	a, _ := json.Marshal(before)
	b, _ := json.Marshal(after)
	if string(a) != string(b) {
		return fmt.Errorf("sources changed during build; rebuild for reproducible evidence")
	}
	hash, e := hashFile(exe)
	if e != nil {
		return e
	}
	return jsonWrite(filepath.Join(c.out, "build.json"), map[string]any{"executable": exe, "sha256": hash, "sourceHashes": before, "command": cmd.Args})
}
func buildExecutable(c config) string {
	return filepath.Join(c.out, "kaiju-uiconform.exe")
}
func validateBuild(c config) error {
	var b struct {
		Executable   string
		SHA256       string
		SourceHashes map[string]string
	}
	if e := jsonRead(filepath.Join(c.out, "build.json"), &b); e != nil {
		return fmt.Errorf("fresh recorded build required: %w", e)
	}
	h, e := hashFile(buildExecutable(c))
	if e != nil || h != b.SHA256 {
		return fmt.Errorf("executable hash mismatch")
	}
	now, e := sourceHashes()
	if e != nil {
		return e
	}
	a, _ := json.Marshal(now)
	v, _ := json.Marshal(b.SourceHashes)
	if string(a) != string(v) {
		return fmt.Errorf("build is stale: source/shader/font hashes changed; run build")
	}
	return nil
}
func execute(c config) error {
	var e error
	c.out, e = filepath.Abs(c.out)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(c.out, 0755); e != nil {
		return e
	}
	if c.command == "build" {
		return build(c)
	}
	if c.command == "review" {
		p := filepath.Join(c.out, "index.html")
		if _, e = os.Stat(p); e != nil {
			return e
		}
		fmt.Println(p)
		return nil
	}
	suites := []string{filepath.ToSlash(c.suite)}
	if c.suite == "all" {
		if c.approve || c.command == "audit" {
			return fmt.Errorf("specify one suite for approval or audit")
		}
		suites = []string{
			"integration_testing/html/nes/manifest.json",
			"integration_testing/html/css-motion.json",
			"integration_testing/html/formant.json",
			"integration_testing/html/night_shift.json",
			"integration_testing/html/tide_station.json",
		}
	}
	type fixture struct {
		suite    string
		manifest nescase.Manifest
		test     nescase.Case
		hashes   map[string]string
	}
	var cases []fixture
	allHashes := make(map[string]string)
	seen := make(map[string]bool)
	for _, suite := range suites {
		m, err := nescase.Load(suite)
		if err != nil {
			return err
		}
		hashes, err := m.VerifyInputs(".")
		if err != nil {
			return err
		}
		hashes[suite], err = hashFile(suite)
		if err != nil {
			return err
		}
		maps.Copy(allHashes, hashes)
		if c.command == "audit" {
			if m.Stylesheet == "" {
				return fmt.Errorf("stylesheet audit requires a suite with an external stylesheet")
			}
			source, err := os.ReadFile(m.Stylesheet)
			if err != nil {
				return err
			}
			c.suite = suite
			return writeAudit(c, m, hashes, string(source))
		}
		for _, v := range m.Cases {
			if c.caseID != "" && v.ID != c.caseID {
				continue
			}
			if seen[v.ID] {
				return fmt.Errorf("duplicate case ID across suites: %q", v.ID)
			}
			seen[v.ID] = true
			cases = append(cases, fixture{suite, m, v, hashes})
		}
	}
	if len(cases) == 0 {
		return fmt.Errorf("unknown case %q", c.caseID)
	}
	if c.command == "capture" || c.command == "run" || c.command == "bench" {
		if c.command == "run" && !c.noBuild {
			if e = build(c); e != nil {
				return e
			}
		}
		if e = validateBuild(c); e != nil {
			return e
		}
	}
	var rows []result
	perf := map[string]any{}
	var failures []error
	for _, item := range cases {
		c.suite = item.suite
		v, m, hashes := item.test, item.manifest, item.hashes
		dir := filepath.Join(c.out, "cases", v.ID)
		if e = os.MkdirAll(dir, 0755); e != nil {
			return e
		}
		r := result{ID: v.ID, Status: "CAPTURED"}
		switch c.command {
		case "capture", "run", "bench":
			e = capture(c, v, dir)
			if e == nil && c.command == "run" {
				r = compare(c, m, v, dir, hashes)
				if r.Status != "PASS" {
					e = errors.New(r.Error)
				}
			}
		case "reference":
			if c.approve {
				e = approve(c, m, v, dir)
			} else if c.record {
				e = reference(c, v, dir)
			} else {
				e = fmt.Errorf("reference requires explicit --record or --approve")
			}
		case "compare":
			r = compare(c, m, v, dir, hashes)
			if r.Status != "PASS" && r.Status != "MATCH" {
				e = errors.New(r.Error)
			}
		default:
			e = fmt.Errorf("unimplemented command %s", c.command)
		}
		if e != nil {
			if r.Status == "CAPTURED" {
				r.Status = "ERROR"
				var blocked *nescase.UnsupportedError
				if errors.As(e, &blocked) {
					r.Status = "BLOCKED"
				}
				r.Error = e.Error()
			}
			failures = append(failures, fmt.Errorf("%s: %s (details in report and case logs)", v.ID, r.Status))
		}
		var engineMeta, refMeta map[string]any
		_ = jsonRead(filepath.Join(dir, "engine.json"), &engineMeta)
		_ = jsonRead(filepath.Join(dir, "reference.json"), &refMeta)
		if engineMeta["kind"] == "engine" && engineMeta["caseID"] == v.ID && engineMeta["backend"] == c.backend && engineMeta["counters"] != nil {
			perf[v.ID] = map[string]any{"counters": engineMeta["counters"], "readinessFrames": engineMeta["readinessFrames"]}
		}
		r.Details = fmt.Sprintf("backend: %v | client: %vx%v DPR %v | readiness frames: %v\nbrowser: %v | platform: %v | text rasterization: %v | counters: %v\nbuild provenance: engine.json (source/executable/shader hashes)", engineMeta["backend"], engineMeta["width"], engineMeta["height"], engineMeta["dpr"], engineMeta["readinessFrames"], refMeta["browser"], refMeta["platform"], refMeta["textRasterization"], engineMeta["counters"])
		rows = append(rows, r)
		brief := r.Error
		if len(brief) > 240 {
			brief = brief[:240] + "... (see metrics-diff.json)"
		}
		fmt.Println(v.ID, r.Status, brief)
	}
	if e = jsonWrite(filepath.Join(c.out, "run.json"), map[string]any{"command": c.command, "backend": c.backend, "caseCount": len(cases), "results": rows, "inputHashes": allHashes}); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(c.out, "index.html"), []byte(renderReport(rows)), 0644); e != nil {
		return e
	}
	if c.command == "bench" || c.command == "run" {
		if e = jsonWrite(filepath.Join(c.out, "benchmarks.json"), map[string]any{"backend": c.backend, "measuredCases": len(perf), "cases": perf, "inputHashes": allHashes, "note": "Kaiju document counts at frame submission and frames to readiness."}); e != nil {
			return e
		}
	}
	return errors.Join(failures...)
}
func capture(c config, v nescase.Case, dir string) error {
	for _, name := range []string{"engine.png", "engine.json", "unsettled.png", "unsettled.json"} {
		if e := os.Remove(filepath.Join(dir, name)); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	if e := nescase.NativeSupport(v); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, buildExecutable(c), "-integrationtest=uiconform", "-renderthread=false")
	// The raw editor assets are rooted at src relative to the repository root.
	cmd.Dir = ".."
	cmd.Env = append(os.Environ(), fmt.Sprintf("KAIJU_UI_SCALE=%g", v.DPR), "KAIJU_NES_SUITE="+c.suite, "KAIJU_NES_CASE="+v.ID, "KAIJU_NES_OUT="+dir, fmt.Sprintf("KAIJU_NES_MAX_FRAMES=%d", c.maxFrames))
	stdout, e := os.Create(filepath.Join(dir, "stdout.log"))
	if e != nil {
		return e
	}
	defer stdout.Close()
	stderr, e := os.Create(filepath.Join(dir, "stderr.log"))
	if e != nil {
		return e
	}
	defer stderr.Close()
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if e = cmd.Run(); e != nil {
		return fmt.Errorf("%s capture failed (%v); see %s", c.backend, e, filepath.Join(dir, "stderr.log"))
	}
	img, e := readPNG(filepath.Join(dir, "engine.png"))
	if e != nil {
		return e
	}
	if e = v.ValidatePixels(img.Bounds().Dx(), img.Bounds().Dy()); e != nil {
		return e
	}
	if blank(img) {
		return fmt.Errorf("blank engine capture")
	}
	var meta map[string]any
	if e = jsonRead(filepath.Join(dir, "engine.json"), &meta); e != nil {
		return e
	}
	var b any
	if e = jsonRead(filepath.Join(c.out, "build.json"), &b); e != nil {
		return e
	}
	meta["build"] = b
	meta["pngSHA256"], e = hashFile(filepath.Join(dir, "engine.png"))
	if e != nil {
		return e
	}
	return jsonWrite(filepath.Join(dir, "engine.json"), meta)
}
func reference(c config, v nescase.Case, dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	args := []string{"tools/uiconform/browser.mjs", "--suite", c.suite, "--case", v.ID, "--out", dir, "--browser", c.browser}
	if c.grayscaleText {
		args = append(args, "--text-rasterization", "grayscale")
	}
	cmd := exec.CommandContext(ctx, "node", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e := cmd.Run(); e != nil {
		return fmt.Errorf("browser reference failed: %w", e)
	}
	img, e := readPNG(filepath.Join(dir, "reference.png"))
	if e != nil {
		return e
	}
	if e = v.ValidatePixels(img.Bounds().Dx(), img.Bounds().Dy()); e != nil {
		return e
	}
	if blank(img) {
		return fmt.Errorf("blank browser reference")
	}
	return nil
}
func readPNG(p string) (image.Image, error) {
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return png.Decode(f)
}
func blank(img image.Image) bool {
	b := img.Bounds()
	first := color.NRGBAModel.Convert(img.At(b.Min.X, b.Min.Y))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.NRGBAModel.Convert(img.At(x, y)) != first {
				return false
			}
		}
	}
	return true
}
func approve(c config, m nescase.Manifest, v nescase.Case, dir string) error {
	var meta map[string]any
	if e := jsonRead(filepath.Join(dir, "reference.json"), &meta); e != nil {
		return e
	}
	inputs, e := m.VerifyInputs(".")
	if e != nil {
		return e
	}
	suiteHash, e := hashFile(c.suite)
	if e != nil {
		return e
	}
	inputs[c.suite] = suiteHash
	wantInputs, _ := json.Marshal(inputs)
	candidateInputs, _ := json.Marshal(meta["inputHashes"])
	if string(wantInputs) != string(candidateInputs) || meta["caseID"] != v.ID {
		return fmt.Errorf("candidate input/case metadata does not match current suite")
	}
	h, e := hashFile(filepath.Join(dir, "reference.png"))
	if e != nil {
		return e
	}
	if e = validateApproval(meta, h, c.candidate); e != nil {
		return e
	}
	if m.Font.SHA256 == "" || m.Font.LicenseSHA256 == "" {
		return fmt.Errorf("approval requires pinned source font and license hashes")
	}
	target := filepath.Join(filepath.Dir(c.suite), v.Reference)
	if e = os.MkdirAll(filepath.Dir(target), 0755); e != nil {
		return e
	}
	b, e := os.ReadFile(filepath.Join(dir, "reference.png"))
	if e != nil {
		return e
	}
	if e = os.WriteFile(target, b, 0644); e != nil {
		return e
	}
	meta["approved"] = true
	meta["caseID"] = v.ID
	if e = jsonWrite(target+".json", meta); e != nil {
		return e
	}
	got, e := hashFile(target)
	if e != nil || got != h {
		return fmt.Errorf("approved reference readback failed")
	}
	return nil
}
func compare(c config, m nescase.Manifest, v nescase.Case, dir string, hashes map[string]string) result {
	if e := nescase.NativeSupport(v); e != nil {
		return result{ID: v.ID, Status: "BLOCKED", Error: e.Error()}
	}
	r := result{ID: v.ID, Status: "RED"}
	fail := func(e error) result { r.Error = e.Error(); return r }
	a, e := readPNG(filepath.Join(dir, "reference.png"))
	if e != nil {
		return fail(e)
	}
	b, e := readPNG(filepath.Join(dir, "engine.png"))
	if e != nil {
		return fail(e)
	}
	if blank(a) || blank(b) {
		return fail(fmt.Errorf("blank capture"))
	}
	if e = v.ValidatePixels(a.Bounds().Dx(), a.Bounds().Dy()); e != nil {
		return fail(e)
	}
	n, e := differentPixels(a, b)
	if e != nil {
		return fail(e)
	}
	r.Mismatch = n
	diff := image.NewNRGBA(a.Bounds())
	for y := 0; y < a.Bounds().Dy(); y++ {
		for x := 0; x < a.Bounds().Dx(); x++ {
			if color.NRGBAModel.Convert(a.At(x, y)) != color.NRGBAModel.Convert(b.At(x, y)) {
				diff.Set(x, y, color.NRGBA{255, 0, 100, 255})
			} else {
				diff.Set(x, y, color.NRGBA{30, 30, 30, 255})
			}
		}
	}
	f, e := os.Create(filepath.Join(dir, "diff.png"))
	if e != nil {
		return fail(e)
	}
	e = png.Encode(f, diff)
	closeErr := f.Close()
	if e != nil {
		return fail(e)
	}
	if closeErr != nil {
		return fail(closeErr)
	}
	var ref, eng map[string]any
	if e = jsonRead(filepath.Join(dir, "reference.json"), &ref); e != nil {
		return fail(e)
	}
	if e = jsonRead(filepath.Join(dir, "engine.json"), &eng); e != nil {
		return fail(e)
	}
	var problems []string
	if focus, recorded := ref["focus"]; recorded && eng["focus"] != focus {
		problems = append(problems, fmt.Sprintf("focused element: %v != %v", eng["focus"], focus))
	}
	if !isBrowserReference(ref) {
		problems = append(problems, "reference provenance is not a browser candidate")
	}
	if eng["kind"] != "engine" || eng["backend"] != c.backend {
		problems = append(problems, "engine backend/provenance mismatch")
	}
	for _, meta := range []map[string]any{ref, eng} {
		recorded, _ := json.Marshal(meta["inputHashes"])
		expected, _ := json.Marshal(hashes)
		if string(recorded) != string(expected) {
			problems = append(problems, "input hashes differ")
		}
		if meta["caseID"] != v.ID {
			problems = append(problems, "case ID mismatch")
		}
	}
	var approved map[string]any
	path := filepath.Join(filepath.Dir(c.suite), v.Reference)
	h, _ := hashFile(filepath.Join(dir, "reference.png"))
	pin, _ := hashFile(path)
	needsReview := !c.pair && (jsonRead(path+".json", &approved) != nil || approved["approved"] != true || h != pin)
	if c.pair {
		engineHash, err := hashFile(filepath.Join(dir, "engine.png"))
		if err != nil || eng["pngSHA256"] != engineHash || ref["pngSHA256"] != h {
			problems = append(problems, "image differs from its recorded capture")
		}
		if eng["status"] != "CAPTURED" || eng["build"] == nil {
			problems = append(problems, "native capture or build provenance missing")
		}
	}
	if n != 0 {
		problems = append(problems, fmt.Sprintf("%d exact pixel mismatches", n))
	}
	rm, _ := ref["metrics"].(map[string]any)
	em, _ := eng["metrics"].(map[string]any)
	for _, id := range v.Measure {
		if rm[id] == nil || em[id] == nil {
			problems = append(problems, "missing requested measurement "+id)
		}
	}
	deltas, metricErrors := metricDifferences(rm, em)
	problems = append(problems, metricErrors...)
	if len(problems) == 0 {
		r.Status = "PASS"
		if c.pair {
			r.Status = "MATCH"
		} else if needsReview {
			r.Status = "AWAITING REVIEW"
		}
	}
	if needsReview {
		problems = append(problems, "browser candidate not human-approved")
	}
	if e = jsonWrite(filepath.Join(dir, "metrics-diff.json"), map[string]any{"status": r.Status, "mismatchPixels": n, "geometryToleranceCSSPx": 0.5, "rectDeltas": deltas, "errors": problems, "referenceMetrics": ref["metrics"], "engineMetrics": eng["metrics"]}); e != nil {
		return fail(e)
	}
	r.Error = strings.Join(problems, "; ")
	return r
}
