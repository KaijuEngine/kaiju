// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func checkWebModule(t *testing.T, source string) {
	t.Helper()
	if !strings.Contains(source, "@vertex fn vsMain") || !strings.Contains(source, "@fragment fn fsMain") {
		t.Fatal("missing WebGPU entry point")
	}
	checkWebSyntax(t, source)
}

func checkWebSyntax(t *testing.T, source string) {
	t.Helper()
	if _, err := exec.LookPath("tint"); err == nil {
		path := filepath.Join(t.TempDir(), "shader.wgsl")
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("tint", "--format", "wgsl", path)
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("WGSL validation: %v\n%s", err, msg)
		}
	}
}

func TestWebStockShaders(t *testing.T) {
	t.Run("skylight", func(t *testing.T) { checkWebSyntax(t, webSkySolve) })
	t.Run("vfx", func(t *testing.T) {
		for _, n := range []int{1, 4} {
			source, err := webVFXShader(uint32(spriteStride), n, n == 4)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(source, webLightGridBinding) != (n == 4) {
				t.Fatal("only cinematic sprites should use local light storage")
			}
			checkWebModule(t, source)
		}
	})
	for _, name := range []string{"ui", "text", "css_ui", "css_text", "motion", "sprite", "text3d", "unlit", "basic", "pbr", "pbr_skinned", "light_depth", "light_depth_masked"} {
		t.Run(name, func(t *testing.T) {
			layout := stockInstanceLayout(name)
			if name == "motion" {
				layout = modelRecord()
			}
			d := ShaderData{Name: name, InstanceLayout: layout}
			pass := "opaque"
			if strings.HasPrefix(name, "light_depth") {
				pass = "shadow"
			}
			n := 1
			if strings.HasPrefix(name, "pbr") {
				n = 4
			}
			source, err := webShader(&Shader{data: d.Compile()}, pass, n)
			if err != nil {
				t.Fatal(err)
			}
			if name == "motion" && !strings.Contains(source, "shapeDistance(") {
				t.Fatal("motion shader fell back to default mesh shader")
			}
			checkWebModule(t, source)
		})
	}
}

func TestWebSceneReads(t *testing.T) {
	doc := materials.New("Scene", materials.DomainUnlit)
	doc.Nodes = []materials.Node{materials.Apply("uv", "uv"), materials.Apply("read", "scene_color", "uv"), materials.Apply("depth", "scene_depth", "uv")}
	doc.Outputs = map[string]string{"color": "read", "opacity": "depth"}
	p, err := materials.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	mp := MaterialProgram{Surface: MaterialModule{Shader: ShaderData{Name: "material/test", InstanceLayout: modelRecord()}}}
	if err := CookWebMaterial(&mp, p, materials.MeshWGSL{}); err == nil {
		t.Fatal("opaque pass accepted a feedback loop")
	}
	if err := CookWebMaterial(&mp, p, materials.MeshWGSL{Blend: "transparent"}); err != nil {
		t.Fatal(err)
	}
	checkWebModule(t, mp.Surface.Shader.WGSL)
}

func TestWebMaterial(t *testing.T) {
	doc := materials.New("Tinted", materials.DomainSurface)
	doc.Parameters = []materials.Parameter{{ID: "tint", Type: materials.Color}, {ID: "amount", Type: materials.Float}}
	doc.Nodes = []materials.Node{{ID: "tint", Op: "param", Ref: "tint"}, {ID: "amount", Op: "param", Ref: "amount"}}
	doc.Outputs = map[string]string{"color": "tint", "opacity": "amount"}
	p, err := materials.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	attrs, err := p.RendererLayout()
	if err != nil {
		t.Fatal(err)
	}
	sd := ShaderData{Name: "material/test", InstanceLayout: modelRecord()}
	for _, a := range attrs.Attributes {
		sd.InstanceLayout.appendField(a.Type)
		sd.Properties = append(sd.Properties, ShaderProperty{ID: a.Name, Type: a.Type, Location: a.Location})
	}
	mp := MaterialProgram{Surface: MaterialModule{Shader: sd}, Shadow: &MaterialModule{Shader: sd}}
	opt := materials.MeshWGSL{PBR: true, Blend: "masked", Skinned: true, AlphaCutoff: .37}
	if err := CookWebMaterial(&mp, p, opt); err != nil {
		t.Fatal(err)
	}
	for _, s := range []ShaderData{mp.Surface.Shader, mp.Shadow.Shader} {
		d := s.Compile()
		if !strings.Contains(d.WGSL, "read1(base + 16u)") || !strings.Contains(d.WGSL, "0.37") || !strings.Contains(d.WGSL, "skinMatrix(") {
			t.Fatal("lost packed field, alpha cutoff or skinning")
		}
		checkWebModule(t, d.WGSL)
	}
	if !strings.Contains(mp.Surface.Shader.WGSL, "read3(base + 17u)") || strings.Contains(mp.Shadow.Shader.WGSL, "read3(base + 17u)") {
		t.Fatal("wrong surface/shadow parameter set")
	}
	sd.Properties[0].ID = "stale"
	if err := CookWebMaterial(&mp, p, opt); err == nil {
		t.Fatal("accepted stale record")
	}
}

// Optional integration check, independent of a GPU or an installed browser.
// Point KAIJU_WEB_MATERIALS at a project's Content tree and put Tint on PATH.
func TestWebProjectMaterials(t *testing.T) {
	root := os.Getenv("KAIJU_WEB_MATERIALS")
	if root == "" {
		t.Skip("set KAIJU_WEB_MATERIALS to validate an external project")
	}
	if _, err := exec.LookPath("tint"); err != nil {
		t.Fatal(err)
	}
	n := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || filepath.Ext(path) != ".material" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var src struct {
			Program *MaterialProgram
			Studio  *struct {
				Document               materials.Document
				PBR, Skinned, TwoSided bool
				Blend                  string
				Cutoff                 matrix.Float
			}
		}
		if err := json.Unmarshal(raw, &src); err != nil {
			return err
		}
		if src.Program == nil || src.Studio == nil {
			return nil
		}
		n++
		t.Run(entry.Name(), func(t *testing.T) {
			s := src.Studio
			p, err := materials.Compile(s.Document)
			if err != nil {
				t.Fatal(err)
			}
			if err := CookWebMaterial(src.Program, p, materials.MeshWGSL{Skinned: s.Skinned, PBR: s.PBR, TwoSided: s.TwoSided, Blend: s.Blend, AlphaCutoff: s.Cutoff}); err != nil {
				t.Fatal(err)
			}
			checkWebModule(t, src.Program.Surface.Shader.WGSL)
			if src.Program.Shadow != nil {
				checkWebModule(t, src.Program.Shadow.Shader.WGSL)
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("did not find any Studio mesh materials")
	}
}
