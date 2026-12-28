package mesh_terrain

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// This is a Geometry Script comparison and a live inspection of the Mesh
// Partition tool defaults. It does not drive an interactive UE tool session.
func TestTerrainUEProbe(t *testing.T) {
	if os.Getenv("KAIJU_UE_RUN") != "1" {
		t.Skip("opt in with KAIJU_UE_RUN=1 and KAIJU_UE_ENGINE")
	}
	engine := os.Getenv("KAIJU_UE_ENGINE")
	if runtime.GOOS != "windows" || !filepath.IsAbs(engine) {
		t.Fatal("set KAIJU_UE_ENGINE to a local UE 5.9 Engine directory on Windows")
	}
	// UE's filesystem DDC caps the cache directory at 119 characters.
	if len(os.TempDir()) > 75 {
		root, err := filepath.Abs("../../..")
		requireEdit(t, err)
		t.Setenv("TMP", root)
	}
	dir := t.TempDir()
	for _, d := range []string{"Content", "Config", "User", "Cache", "Temp"} {
		requireEdit(t, os.Mkdir(filepath.Join(dir, d), 0700))
	}
	write := func(name string, data []byte) {
		t.Helper()
		requireEdit(t, os.WriteFile(filepath.Join(dir, name), data, 0600))
	}
	write("TerrainProbe.uproject", []byte(`{
		"FileVersion":3,
		"DisableEnginePluginsByDefault":true,
		"Plugins":[
			{"Name":"ACLPlugin","Enabled":true},
			{"Name":"Cascade","Enabled":true},
			{"Name":"PythonScriptPlugin","Enabled":true},
			{"Name":"MeshPartition","Enabled":true},
			{"Name":"MeshTerrainMode","Enabled":true},
			{"Name":"GeometryScripting","Enabled":true}
		]
	}`))
	probe, err := os.ReadFile(filepath.Join("testdata", "ue_probe.py"))
	requireEdit(t, err)
	write("probe.py", probe)
	fixtures := [][2]float64{{6, 4}, {3.5, 1.25}}
	data, err := json.Marshal(fixtures)
	requireEdit(t, err)
	write("fixture.json", data)
	expected := terrainPaletteDefaults()
	request := map[string][]string{}
	for className, props := range expected {
		for prop := range props {
			request[className] = append(request[className], prop)
		}
	}
	data, err = json.Marshal(request)
	requireEdit(t, err)
	write("palette.json", data)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(engine, "Binaries", "Win64", "UnrealEditor-Cmd.exe"),
		filepath.Join(dir, "TerrainProbe.uproject"), "-run=pythonscript", "-script="+filepath.Join(dir, "probe.py"),
		"-UserDir="+filepath.Join(dir, "User"), "-LocalDataCachePath="+filepath.Join(dir, "Cache"), "-DDC=(Local)",
		"-NoTraceServer", "-NoZenAutoLaunch", "-NoP4", "-NoLiveCoding", "-NoAnalytics", "-NoSendAnalytics", "-NoNetwork", "-NoPythonPipInstall",
		"-NoSaveConfig", "-NullRHI", "-NoSound", "-NoSplash", "-Unattended", "-NoCrashDialog", "-stdout", "-FullStdOutLogOutput", "-NoShaderCompile")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TEMP="+filepath.Join(dir, "Temp"), "TMP="+filepath.Join(dir, "Temp"),
		"LOCALAPPDATA="+filepath.Join(dir, "User"), "APPDATA="+filepath.Join(dir, "User"), "USERPROFILE="+filepath.Join(dir, "User"),
		"UE-LocalDataCachePath="+filepath.Join(dir, "Cache"), "UE-SharedDataCachePath=None", "PIP_NO_INDEX=1",
		"UE_SKIP_UBT_SDK_SETUP=1", "UE_SDKS_ROOT=",
		"PYTHONNOUSERSITE=1", "PYTHONDONTWRITEBYTECODE=1", "UE_PYTHONPATH=", "PYTHONPATH=")
	// A helper inherited from the editor can keep an output pipe open.
	// A file lets the test finish as soon as the commandlet exits.
	logPath := filepath.Join(dir, "probe.log")
	log, err := os.Create(logPath)
	requireEdit(t, err)
	cmd.Stdout, cmd.Stderr = log, log
	t.Log("Running local editor in", dir)
	runErr := cmd.Run()
	requireEdit(t, log.Close())
	result, readErr := os.ReadFile(filepath.Join(dir, "probe.json"))
	if runErr != nil || readErr != nil {
		out, _ := os.ReadFile(logPath)
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, ": Error:") {
				t.Log(line)
			}
		}
		t.Fatalf("UE probe failed (%v, report %v): %s", runErr, readErr, out[max(len(out)-3200, 0):])
	}
	var ue struct {
		Engine    string
		Steps     int          `json:"expand_steps"`
		Step      matrix.Float `json:"expand_step_m"`
		Even      bool         `json:"expand_even"`
		Corner    matrix.Float `json:"expand_corner"`
		Mirror    bool         `json:"expand_mirror"`
		MinSpan   int          `json:"expand_min_span"`
		Neighbor  bool         `json:"expand_neighbor"`
		Spacing   matrix.Float `json:"spline_spacing"`
		Offset    matrix.Float `json:"spline_offset"`
		Fit       bool         `json:"spline_fit"`
		Limit     int          `json:"spline_fit_limit"`
		Tolerance matrix.Float `json:"spline_tolerance"`
		Merge     bool         `json:"merge_weld"`
		Weld      bool         `json:"resection_weld"`
		Layout    [3]int       `json:"resection_layout"`
		Samples   [][]probeMeasure
		Palette   map[string]map[string]float64
	}
	requireEdit(t, json.Unmarshal(result, &ue))
	count := 0
	for name, props := range expected {
		for field, kaiju := range props {
			live, ok := ue.Palette[name][field]
			if !ok || math.Abs(kaiju-live) > 1e-5 {
				t.Errorf("%s.%s: Kaiju %g, UE %g (present=%v)", name, field, kaiju, live, ok)
			}
			count++
		}
	}
	t.Logf("Compared %d palette values from %d classes", count, len(expected))
	t.Logf("live reference: %s", result)
	if !strings.HasPrefix(ue.Engine, "5.9.0") || len(ue.Samples) != len(fixtures) {
		t.Fatal("expected UE 5.9.0 and a result for each fixture")
	}
	e, r := DefaultOperation("expand"), DefaultOperation("resection")
	if e.Iterations != ue.Steps || e.StepSize != ue.Step || e.CornerAngle != ue.Corner || e.EvenSteps != ue.Even ||
		e.MinSpan != ue.MinSpan || e.NeighborFrames != ue.Neighbor ||
		e.MirrorCorners != ue.Mirror || r.WeldEdges != ue.Weld || [3]int{r.SectionsX, max(1, r.SectionsY), r.SectionsZ} != ue.Layout ||
		(DefaultOperation("merge").Mode == "weld") != ue.Merge {
		t.Error("Mesh Partition tool defaults differ")
	}
	s := DefaultOperation("drawSpline")
	if s.PathSpacing != ue.Spacing || s.Value != ue.Offset || s.FitSurface != ue.Fit ||
		s.MaxFitPoints != ue.Limit || s.FitTolerance != ue.Tolerance {
		t.Error("Draw Spline tool defaults differ")
	}
	for i, size := range fixtures {
		source, err := Grid(matrix.Float(size[0]), matrix.Float(size[1]), 1, 1)
		requireEdit(t, err)
		op := DefaultOperation("convert")
		op.Source, op.SectionsX = &source, 2
		m := buildGeometry(t, op)
		parts := Sections(&m)
		rows := ue.Samples[i]
		if len(rows) != 3 || len(parts) != 2 {
			t.Fatal("expected source and two cut sections")
		}
		if rows[1].Bounds[0] > rows[2].Bounds[0] {
			rows[1], rows[2] = rows[2], rows[1]
		}
		for j, part := range []Mesh{source, parts[0], parts[1]} {
			checkProbeMeasure(t, part, rows[j])
		}
	}
}

type probeMeasure struct {
	Faces  int
	Area   float64
	Bounds [4]float64
}

// Map comparable scalar CDOs into UE units. Tool setup can override a CDO,
// so only properties also used by the active tool belong here.
func terrainPaletteDefaults() map[string]map[string]float64 {
	fields := map[string]map[string]float64{}
	cm := func(v matrix.Float) float64 { return float64(v) * 100 }
	flag := func(v bool) float64 {
		if v {
			return 1
		}
		return 0
	}
	for id, name := range map[string]string{
		"box": "Box", "plane": "Rectangle", "sphere": "Sphere", "cylinder": "Cylinder",
		"cone": "Cone", "capsule": "Capsule", "torus": "Torus", "arrow": "Arrow",
		"disc": "Disc", "stairs": "Stairs",
	} {
		op := DefaultOperation(id)
		p := map[string]float64{"bAlignToNormal": flag(op.AlignNormal)}
		n, slices := float64(op.Segments), float64(op.ShapeSlices)
		switch id {
		case "box":
			p["Width"], p["Depth"], p["Height"] = cm(op.Size[0]), cm(op.Size[2]), cm(op.Size[1])
			p["WidthSubdivisions"], p["DepthSubdivisions"], p["HeightSubdivisions"] = float64(op.SegmentsX), float64(op.SegmentsZ), float64(op.SegmentsY)
		case "plane":
			p["Width"], p["Depth"] = cm(op.Size[0]), cm(op.Size[2])
			p["WidthSubdivisions"], p["DepthSubdivisions"] = n, n
			p["CornerRadius"], p["CornerSlices"] = cm(op.ShapeRadius), slices
		case "sphere":
			p["Radius"], p["Subdivisions"] = cm(op.ShapeRadius), n
			p["HorizontalSlices"], p["VerticalSlices"] = n, slices
		case "cylinder", "cone":
			p["Radius"], p["Height"] = cm(op.ShapeRadius), cm(op.Size[1])
			p["RadialSlices"], p["HeightSubdivisions"] = n, float64(op.SegmentsY)
		case "capsule":
			p["Radius"], p["CylinderLength"] = cm(op.ShapeRadius), cm(op.ShapeLength)
			p["CylinderSlices"], p["HemisphereSlices"], p["CylinderSubdivisions"] = n, slices, float64(op.SegmentsY)
		case "torus":
			p["MajorRadius"], p["MinorRadius"] = cm(op.ShapeRadius), cm(op.ShapeMinorRadius)
			p["MajorSlices"], p["MinorSlices"] = n, slices
		case "arrow":
			p["ShaftRadius"], p["ShaftHeight"] = cm(op.ShapeRadius), cm(op.ShapeLength)
			p["HeadRadius"], p["HeadHeight"] = cm(op.ShapeMinorRadius), cm(op.ShapeHeadLength)
			p["RadialSlices"], p["HeightSubdivisions"] = n, float64(op.SegmentsY)
		case "disc":
			p["Radius"], p["HoleRadius"] = cm(op.ShapeRadius), cm(op.ShapeMinorRadius)
			p["RadialSlices"], p["RadialSubdivisions"] = n, slices
		case "stairs":
			p["NumSteps"], p["InnerRadius"] = n, cm(op.ShapeRadius)
			p["CurveAngle"], p["SpiralAngle"] = float64(op.ShapeAngle), float64(op.ShapeAngle)
			p["StepWidth"], p["StepHeight"], p["StepDepth"] = cm(op.ShapeStep[0]), cm(op.ShapeStep[1]), cm(op.ShapeStep[2])
		}
		fields["MeshModelingTools.Procedural"+name+"ToolProperties"] = p
	}
	for id, name := range map[string]string{
		"offset": "StandardSculpt", "move": "Move", "smooth": "Smooth", "pinch": "Pinch",
		"flatten": "Flatten", "erase": "EraseSculptLayer", "heightSculpt": "MeshHeightSculpt",
		"heightFlatten": "MeshHeightSculptFlatten", "slopeErode": "MeshHeightSculptSlopeErode",
		"heightSmooth": "HeightSmooth",
	} {
		op := DefaultOperation(id)
		p := map[string]float64{"Strength": float64(op.Strength), "Falloff": float64(op.Falloff)}
		module := "MeshModelingTools."
		if IsHeightBrush(id) {
			module = "MeshPartitionModelingToolset."
		}
		switch id {
		case "smooth":
			p["bPreserveUVFlow"] = flag(op.Brush.PreserveUV)
		case "pinch":
			p["bPerpDamping"] = flag(op.Brush.PerpDamping)
		case "heightFlatten":
			p["bFlattenToTarget"], p["ZGridSnap"] = flag(!op.Brush.StrokeStart), cm(op.Brush.Snap)
		case "slopeErode":
			p["Iterations"], p["ErodeStrength"], p["SmoothingBlend"] = float64(op.Iterations), float64(op.Brush.ErosionBias), float64(op.Brush.SmoothingBlend)
		case "heightSmooth":
			p["Iterations"] = float64(op.Iterations)
		}
		fields[module+name+"BrushOpProps"] = p
	}
	paint := DefaultOperation("vertexPaint")
	fields["MeshModelingTools.VertexPaintBasicProperties"] = map[string]float64{
		"Strength": float64(paint.Strength), "SmoothStrength": float64(paint.Brush.ShiftStrength),
		"bIsPaintPressureEnabled": flag(paint.Brush.StrengthPressure), "bIsErasePressureEnabled": flag(paint.Brush.ErasePressure),
		"bHardEdges": flag(paint.Brush.HardEdges),
	}
	fields["MeshModelingTools.VertexPaintBrushFilterProperties"] = map[string]float64{
		"AngleThreshold": float64(paint.Brush.FaceAngle), "bShowHitColor": flag(paint.Brush.ShowHitColor),
	}
	const mp = "MeshPartitionEditor."
	mesh := DefaultOperation("mesh")
	fields[mp+"MeshProjectModifier"] = map[string]float64{
		"VerticalExtentUp": cm(mesh.ReachUp), "VerticalExtentDown": cm(mesh.ReachDown),
		"bUseRelativeProjectionDirection": flag(mesh.RelativeAxis), "BlendSoftness": float64(mesh.BlendSoftness),
	}
	texture := DefaultOperation("texture")
	fields[mp+"TexturePatchHeightEntry"] = map[string]float64{
		"SelfMaskTolerance": float64(texture.SelfMask), "EncodingScale": cm(texture.Strength),
		"ZeroInEncoding": float64(texture.Value), "SoftnessParameter": float64(texture.BlendSoftness),
	}
	lattice := DefaultOperation("lattice")
	fields[mp+"LatticeModifier"] = map[string]float64{
		"LatticeResolution.X": float64(lattice.CageX), "LatticeResolution.Y": float64(lattice.CageZ), "LatticeResolution.Z": float64(lattice.CageY),
		"Extents.X": cm(lattice.Radius), "Extents.Y": cm(lattice.Radius), "Extents.Z": cm(lattice.Radius),
	}
	patch := DefaultOperation("patch")
	fields[mp+"PatchModifier"] = map[string]float64{
		"Radius": cm(patch.Radius * (1 - patch.Falloff)), "Falloff": cm(patch.Radius * patch.Falloff),
		"MaxZDistance": cm(patch.ReachUp + patch.ReachDown),
	}
	boolean := DefaultOperation("boolean")
	fields[mp+"BooleanModifier"] = map[string]float64{
		"TargetWindingThreshold": float64(boolean.TargetWinding), "ToolWindingThreshold": float64(boolean.ToolWinding),
		"bDrawLocalBounds": flag(boolean.CutterLocalBounds), "bDrawWorldBounds": flag(boolean.CutterWorldBounds),
		"ExpandOperatorBounds.X": cm(boolean.OperatorPadding[0]), "ExpandOperatorBounds.Y": cm(boolean.OperatorPadding[2]), "ExpandOperatorBounds.Z": cm(boolean.OperatorPadding[1]),
	}
	for id, name := range map[string]string{"remesh": "RemeshModifier", "splineRemesh": "SplineRemeshModifier", "noise": "NoiseModifier"} {
		op := DefaultOperation(id)
		p := map[string]float64{}
		if id != "noise" {
			p["RemeshIterations"], p["SmoothingStrength"] = float64(op.Iterations), float64(op.Strength)
			p["bProjectToInputMesh"], p["bResampleUVs"], p["bEdgeFlips"] = flag(op.ProjectBack), flag(op.ResampleUVs), flag(op.EdgeFlips)
			p["PostProcessingIterations"], p["TargetEdgeLength"] = float64(op.PostIterations), cm(op.Frequency)
		}
		if id == "splineRemesh" {
			p["SplineRadius"] = cm(op.Radius)
		} else {
			p["UnscaledCoverage.X"], p["UnscaledCoverage.Y"], p["UnscaledCoverage.Z"] = cm(op.Size[0]), cm(op.Size[2]), cm(op.Size[1])
		}
		fields[mp+name] = p
	}
	pattern := DefaultOperation("pattern")
	const patternClass = "MeshModelingToolsExp.PatternTool"
	fields[patternClass+"Settings"] = map[string]float64{
		"bProjectElementsDown": flag(pattern.PatternProject), "ProjectionOffset": cm(pattern.PatternOffset),
		"bUseRelativeTransforms": flag(pattern.PatternRelative), "bHideSources": flag(pattern.PatternHide),
	}
	fields[patternClass+"_LinearSettings"] = map[string]float64{
		"Count": float64(pattern.Iterations), "Extent": cm(pattern.PatternExtent), "StepSize": cm(pattern.PatternStep), "bCentered": flag(pattern.PatternCentered),
	}
	fields[patternClass+"_GridSettings"] = map[string]float64{
		"CountX": float64(pattern.Iterations), "ExtentX": cm(pattern.PatternExtent), "StepSizeX": cm(pattern.PatternStep), "bCenteredX": flag(pattern.PatternCentered),
		"CountY": float64(pattern.PatternRows), "ExtentY": cm(pattern.PatternRowExtent), "StepSizeY": cm(pattern.PatternRowStep), "bCenteredY": flag(pattern.PatternRowsCentered),
	}
	fields[patternClass+"_ScaleSettings"] = map[string]float64{
		"bProportional": flag(pattern.PatternUniform), "bInterpolate": flag(pattern.PatternResize),
		"StartScale.X": float64(pattern.Scale[0]), "EndScale.X": float64(pattern.PatternEndScale[0]),
	}
	fields[patternClass+"_TranslationSettings"] = map[string]float64{
		"StartTranslation.X": cm(pattern.Delta[0]), "StartTranslation.Y": cm(pattern.Delta[2]), "StartTranslation.Z": cm(pattern.Delta[1]),
		"bInterpolate": flag(pattern.PatternMove),
	}
	fields[patternClass+"_RotationSettings"] = map[string]float64{"bInterpolate": flag(pattern.PatternRotate)}
	fields[patternClass+"_BoundingBoxSettings"] = map[string]float64{
		"bIgnoreTransforms": flag(pattern.PatternIgnoreTransform), "Adjustment": cm(pattern.PatternPadding[0]), "bVisualize": flag(pattern.PatternShowBounds),
	}
	fields[patternClass+"_RadialSettings"] = map[string]float64{
		"Count":  float64(pattern.Iterations),
		"Radius": cm(pattern.PatternRadius), "StartAngle": float64(pattern.PatternStart), "EndAngle": float64(pattern.PatternEnd),
		"AngleShift": float64(pattern.PatternShift), "bOriented": flag(pattern.PatternOriented),
	}
	return fields
}

func checkProbeMeasure(t *testing.T, m Mesh, ref probeMeasure) {
	t.Helper()
	lo, hi := m.Positions[0], m.Positions[0]
	for _, p := range m.Positions {
		lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
	}
	bounds := [4]float64{float64(lo[0]), float64(lo[2]), float64(hi[0]), float64(hi[2])}
	for i, x := range bounds {
		if math.Abs(x-ref.Bounds[i]) > 1e-5 {
			t.Errorf("bounds: %v, UE %v", bounds, ref.Bounds)
			break
		}
	}
	var area float64
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		area += float64(b.Subtract(a).Cross(c.Subtract(a)).Length()) / 2
	}
	if math.Abs(area-ref.Area) > 1e-5 || len(m.Indices)/3 != ref.Faces {
		t.Errorf("area %g faces %d, UE area %g faces %d", area, len(m.Indices)/3, ref.Area, ref.Faces)
	}
}
