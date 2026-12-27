package project

import (
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
)

func TestReleaseStockGraph(t *testing.T) {
	p := guidProject(t)
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := p.fileSystem.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	p.Settings.EntryPointStage = "scene"
	guidAsset(t, p, "Stage", "scene", `{"Id":"scene","effects":"trail","overlay":"hud"}`, "")
	guidAsset(t, p, "Material", "trail", `{"Shader":"fire.shader","RenderPass":"fire.renderpass","MotionShader":"velocity.shader"}`, "")
	guidAsset(t, p, "Template", "hud", `{"Style":"font-weight: 600; font-style: italic;" }`, "")
	guidAsset(t, p, "Template", "hidden", `{"Style":"font-weight: 800; font-family: Dead;" }`, "")
	for _, name := range []string{"used.png", "unused.png", "computed.png", "onlytest.png", "comment.png"} {
		guidAsset(t, p, "Texture", name, "image", "")
	}
	guidWrite(t, p, "src/scene.go", `package main
// "comment.png" and "unused.shader"
const key = "Fixtures/" + "used.png"
var face = r.FontMono
var effect = assets.MaterialDefinitionSpark
`)
	guidWrite(t, p, "src/scene_test.go", `package main; const key = "onlytest.png"`)
	guidWrite(t, p, "kaiju/go.mod", "module kaijuengine.com\n")
	guidWrite(t, p, "kaiju/engine/host.go", "package engine")
	guidWrite(t, p, "kaiju/build/raw_game.go", "package build")
	guidWrite(t, p, "kaiju/rendering/font_faces.go", "package rendering\nconst (\n FontMono = FontFace(\"JetBrainsMono-Regular\")\n)")
	guidWrite(t, p, "kaiju/engine/assets/assets_config.go", "package assets\nconst (\n MaterialDefinitionSpark = \"spark.material\"\n)")
	for _, face := range []string{"OpenSans-Regular", "OpenSans-Regular.css", "OpenSans-Italic", "OpenSans-SemiBold", "OpenSans-SemiBoldItalic", "OpenSans-ExtraBold", "JetBrainsMono-Regular", "Dead", "Pack Me"} {
		for _, suffix := range []string{".bin", ".png", ".strikes.zip"} {
			guidWrite(t, p, "database/stock/"+face+suffix, "bytes")
		}
	}
	for name, data := range map[string]string{
		"fire.shader": `{"VertexSpv":"fire.vert.spv"}`, "fire.vert.spv": "code", "fire.renderpass": "{}", "velocity.shader": "{}",
		"spark.material": `{"Textures":[{"Texture":"spark.png"}],"Shader":"fire.shader"}`, "spark.png": "pixels",
		"unused.material": `{"Shader":"unused.shader"}`, "unused.shader": "{}",
		"rigid_motion.renderpass": "{}", "rigid_motion.shaderpipeline": "{}",
		"extension.material": `{"Shader":"extension.shader"}`, "extension.shader": "{}",
		"LICENSE-demo.txt": "license",
	} {
		guidWrite(t, p, "database/stock/"+name, data)
	}
	p.Settings.KeepAssets = "Fixtures/comp*.png, extension.material, Pack Me.bin"
	for _, web := range []bool{false, true} {
		t.Run(map[bool]string{true: "web", false: "native"}[web], func(t *testing.T) {
			out := filepath.Join(p.fileSystem.Name(), "build", "test.dat")
			if err := p.packageTarget(nil, nil, out, archiveTarget{web: web}); err != nil {
				t.Fatal(err)
			}
			ar, err := assets.NewArchiveDatabase(out, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer ar.Close()
			for _, k := range []string{"used.png", "computed.png", "fire.shader", "fire.renderpass", "velocity.shader", "rigid_motion.renderpass", "rigid_motion.shaderpipeline", "OpenSans-Regular.css.strikes.zip", "OpenSans-SemiBold.bin", "OpenSans-SemiBoldItalic.png", "JetBrainsMono-Regular.bin", "spark.material", "spark.png", "extension.material", "extension.shader", "Pack Me.png", "LICENSE-demo.txt"} {
				if !ar.Exists(k) {
					t.Errorf("missing %s", k)
				}
			}
			for _, k := range []string{"hidden", "onlytest.png", "comment.png", "unused.png", "unused.material", "unused.shader", "OpenSans-ExtraBold.bin", "Dead.png", "Dead.strikes.zip"} {
				if ar.Exists(k) {
					t.Errorf("unused %s packaged", k)
				}
			}
			if ar.Exists("fire.vert.spv") == web {
				t.Error("wrong backend shader set")
			}
		})
	}
	for _, pattern := range []string{"missing*.png", "["} {
		p.Settings.KeepAssets = pattern
		if err := p.Package(nil); err == nil || !strings.Contains(err.Error(), "always package") {
			t.Errorf("invalid keep pattern %q: %v", pattern, err)
		}
	}
}

func TestTextlessRelease(t *testing.T) {
	p := guidProject(t)
	p.Settings.EntryPointStage = "plain"
	guidAsset(t, p, "Stage", "plain", `{"Id":"plain"}`, "")
	guidWrite(t, p, "src/main.go", `package main
import (
    _ "kaijuengine.com/engine/ui/markup/css/properties"
    "kaijuengine.com/platform/profiler"
)
// rendering.FontRegular
func main(){ profiler.StartTrace() }`)
	guidWrite(t, p, "database/stock/OpenSans-Regular.bin", "metrics")
	guidWrite(t, p, "database/stock/OpenSans-Regular.css.strikes.zip", "glyphs")
	guidWrite(t, p, "database/stock/console.html", "<b>help</b>")
	guidWrite(t, p, "database/stock/OpenSans-Bold.bin", "metrics")
	if err := p.fileSystem.MkdirAll("build", 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"release", "android-debug", "explicit"} {
		if mode == "explicit" {
			guidWrite(t, p, "src/main.go", "package main\nimport \"kaijuengine.com/engine/systems/console\"")
		}
		target := archiveTarget{platform: "android", debugConsole: mode == "android-debug"}
		if err := p.packageTarget(nil, nil, p.packagePath(), target); err != nil {
			t.Fatal(err)
		}
		ar, err := assets.NewArchiveDatabase(p.packagePath(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"OpenSans-Regular.bin", "OpenSans-Regular.css.strikes.zip", "OpenSans-Bold.bin", "console.html"} {
			if ar.Exists(key) != (mode != "release") {
				t.Errorf("%s: unexpected inclusion or omission of %s", mode, key)
			}
		}
		ar.Close()
	}
}
