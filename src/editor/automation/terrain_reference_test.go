package automation

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
)

// This inventory includes optional tool registrations and deliberately counts
// the attribute editor in both places artists can find it. A mapped ID says
// nothing about numerical equivalence. See the audit for property coverage.
var referencePalettes = map[string]map[string]string{
	"Create":    {"CreateMegaMeshRectangleTool": "rectangle", "HeightmapImport": "heightmap", "DrawSplineTool": "drawSpline", "PatternTool": "pattern"},
	"Edit":      {"ConvertMegaMeshTool": "convert", "ExpandMegaMeshTool": "expand", "SplitMegaMeshTool": "split", "StitchMegaMeshTool": "stitch", "MergeMegaMeshTool": "merge", "ResectionMeshTool": "resection", "EditPivotTool": "pivot", "BakeTransformTool": "transform", "AttributeEditorTool": "editAttributes", "MeshInspectorTool": "inspect", "DuplicateMeshesTool": "duplicate"},
	"Shapes":    {"AddBoxPrimitiveTool": "box", "AddSpherePrimitiveTool": "sphere", "AddCylinderPrimitiveTool": "cylinder", "AddCapsulePrimitiveTool": "capsule", "AddConePrimitiveTool": "cone", "AddTorusPrimitiveTool": "torus", "AddRectanglePrimitiveTool": "plane", "AddDiscPrimitiveTool": "disc", "AddArrowPrimitiveTool": "arrow", "AddStairsPrimitiveTool": "stairs"},
	"Sculpt":    {"SculptMeshOffsetBrushTool": "offset", "SculptMeshMoveBrushTool": "move", "SculptMeshSmoothBrushTool": "smooth", "SculptMeshPinchBrushTool": "pinch", "SculptMeshFlattenBrushTool": "flatten", "SculptMeshEraseLayerTool": "erase", "HeightSculptBrushTool": "heightSculpt", "HeightSmoothBrushTool": "heightSmooth", "HeightFlattenBrushTool": "heightFlatten", "SlopeErodeBrushTool": "slopeErode"},
	"Paint":     {"MeshAttributePaintTool": "paint", "MeshVertexPaintTool": "vertexPaint", "AttributeEditorTool": "attribute"},
	"Modifiers": {"MeshProjectModifier": "mesh", "TexturePatchModifier": "texture", "SplineModifier": "spline", "ProjectMeshLayersModifier": "brush", "NoiseModifier": "noise", "LatticeModifier": "lattice", "PatchModifier": "patch", "BooleanModifier": "boolean", "RemeshModifier": "remesh", "SplineRemeshModifier": "splineRemesh"},
}

func TestTerrainReferencePalettes(t *testing.T) {
	root := os.Getenv("KAIJU_UE_ENGINE")
	names := regexp.MustCompile(`Commands\.Begin(\w+)`)
	modifiers := regexp.MustCompile(`CreatePlaceableItem\(MeshPartition::U(\w+)::StaticClass`)
	comments := regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	count := 0
	for palette, items := range referencePalettes {
		for name, id := range items {
			count++
			if id != "inspect" && !slices.ContainsFunc(mt.Tools(), func(tool mt.Tool) bool { return tool.ID == id && tool.Group == palette }) {
				t.Errorf("%s/%s: missing %s", palette, name, id)
			}
			if _, err := terrainToolDiscovery(id); err != nil {
				t.Error(err)
			}
		}
		if root == "" {
			continue
		}
		path := filepath.Join(root, "Plugins", "Experimental", "MeshTerrainMode", "Source", "MeshTerrainMode", "Private", "Submodes", palette+"Submode.cpp")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		re := names
		if palette == "Modifiers" {
			re = modifiers
		}
		seen := map[string]bool{}
		for _, m := range re.FindAllStringSubmatch(comments.ReplaceAllString(string(data), ""), -1) {
			if _, ok := items[m[1]]; !ok {
				t.Errorf("unmapped %s registration %s", palette, m[1])
			}
			seen[m[1]] = true
		}
		for name := range items {
			if !seen[name] {
				t.Errorf("%s is absent from %s", name, filepath.Base(path))
			}
		}
	}
	t.Logf("%d entries across %d palettes, checked installed reference = %v", count, len(referencePalettes), strings.TrimSpace(root) != "")
}

// This only checks the presence of each distinct identifier in the audit.
// Names may recur across tools with different behavior or documented gaps.
func TestTerrainReferenceProperties(t *testing.T) {
	root := os.Getenv("KAIJU_UE_ENGINE")
	if root == "" {
		t.Skip("set KAIJU_UE_ENGINE to the local Unreal Engine directory")
	}
	docs, err := filepath.Glob(filepath.Join("..", "..", "..", "docs", "editor", "mesh_terrain_audit", "*.md"))
	if err != nil || len(docs) == 0 {
		t.Fatalf("cannot find terrain audit: %v", err)
	}
	listed := map[string]bool{}
	identifier := regexp.MustCompile(`\b[A-Za-z_]\w*\b`)
	for _, doc := range docs {
		data, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range identifier.FindAllString(string(data), -1) {
			listed[name] = true
		}
	}

	// Remove quoted metadata and comments before balancing macro parentheses.
	ignore := regexp.MustCompile(`(?s)"(?:\\.|[^"\\])*"|/\*.*?\*/|//[^\n]*`)
	macro := regexp.MustCompile(`\bUPROPERTY\s*\(`)
	edit := regexp.MustCompile(`(?:^|,)\s*Edit(?:Anywhere|DefaultsOnly|InstanceOnly)\s*(?:,|$)`)
	field := regexp.MustCompile(`^\s*;?[^;={]*?\b([A-Za-z_]\w*)\s*(?:[;={\[]|:\s*\d)`)
	seen := map[string]bool{}
	total := 0
	for _, plugin := range []string{"MeshPartition", "MeshTerrainMode"} {
		source := filepath.Join(root, "Plugins", "Experimental", plugin, "Source")
		before := total
		err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".h") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			header := ignore.ReplaceAllString(string(data), " ")
			for _, loc := range macro.FindAllStringIndex(header, -1) {
				end, depth := loc[1], 1
				for ; end < len(header) && depth > 0; end++ {
					switch header[end] {
					case '(':
						depth++
					case ')':
						depth--
					}
				}
				if depth != 0 {
					t.Fatalf("unclosed UPROPERTY in %s", path)
				}
				if !edit.MatchString(header[loc[1] : end-1]) {
					continue
				}
				match := field.FindStringSubmatch(header[end:])
				if match == nil {
					t.Fatalf("unrecognized editable property in %s at offset %d", path, loc[0])
				}
				name := match[1]
				if !seen[name] && !listed[name] {
					t.Errorf("unlisted property %s in %s", name, filepath.Base(path))
				}
				seen[name] = true
				total++
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d editable declarations", plugin, total-before)
	}
	if total == 0 {
		t.Fatal("no editable properties found")
	}
	t.Logf("%d editable declarations, %d distinct names", total, len(seen))
}
