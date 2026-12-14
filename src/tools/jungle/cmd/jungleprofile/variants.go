package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const content = "editor/editor_embedded_content/editor_content"
const renderer = content + "/renderer"
const maskedSPV = "renderer/spv/pbr_masked.frag.spv"

func readSource(path string) (string, error) {
	b, err := os.ReadFile(path)
	return strings.ReplaceAll(string(b), "\r\n", "\n"), err
}

// A probe with a stale anchor could silently benchmark the original shader.
func replaceOnce(source, old, replacement string) (string, error) {
	if strings.Count(source, old) != 1 {
		return "", fmt.Errorf("review probe after source change to %q", old)
	}
	return strings.Replace(source, old, replacement, 1), nil
}

const cutout = `#ifdef MASKED
	if (alpha < 0.5) discard;
	alpha = 1.0;
#endif`

func shaderVariants(source string) (map[string]string, error) {
	const view = "vec3 V = pbrSafeNormalize(cameraPosition.xyz - fragPos, N);"
	if strings.Count(source, cutout) != 1 || strings.Count(source, view) != 1 {
		return nil, fmt.Errorf("review masked PBR coverage and shading probes")
	}
	coarse := source
	for slot := 1; slot <= 3; slot++ {
		old := fmt.Sprintf("textureGrad(textures[%d], fragTexCoords, duvdx, duvdy)", slot)
		var err error
		coarse, err = replaceOnce(coarse, old, fmt.Sprintf("textureLod(textures[%d], fragTexCoords, 32.0)", slot))
		if err != nil {
			return nil, err
		}
	}
	// Consume every material term so the optimizer keeps those fetches.
	material := source[:strings.Index(source, view)] + `processGBuffer(N);
	outNormal.w = transmission;
	vec3 color = albedo * vec3(metallic, roughness, occlusion) + emission;
	processFinalColor(vec4(color, alpha));
}
`
	coverage := source[:strings.Index(source, cutout)+len(cutout)] + `
	processGBuffer(fragNormal);
	processFinalColor(vec4(baseSample.rgb, alpha));
}
`
	return map[string]string{"control": source, "coarse": coarse, "material": material, "coverage": coverage}, nil
}

// Resolve the existing prefix too, so a junction cannot redirect generated
// content into the tree being probed. Never reuse an output directory.
func freshDir(out string, protected ...string) error {
	parent := filepath.Dir(out)
	var suffix string
	for {
		resolved, err := filepath.EvalSymlinks(parent)
		if err == nil {
			for _, dir := range protected {
				base, err := filepath.EvalSymlinks(dir)
				if err != nil {
					return err
				}
				rel, err := filepath.Rel(base, filepath.Join(resolved, suffix, filepath.Base(out)))
				if err == nil && filepath.IsLocal(rel) {
					return fmt.Errorf("choose a scratch directory outside %s", dir)
				}
			}
			break
		}
		if !os.IsNotExist(err) || parent == filepath.Dir(parent) {
			return err
		}
		suffix = filepath.Join(filepath.Base(parent), suffix)
		parent = filepath.Dir(parent)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		return err
	}
	return os.Mkdir(out, 0755)
}

func compileShaders(src, out string) error {
	dir := filepath.Join(src, renderer)
	if err := freshDir(out, dir); err != nil {
		return err
	}
	source, err := readSource(filepath.Join(dir, "src/pbr.frag"))
	if err != nil {
		return err
	}
	shaders, err := shaderVariants(source)
	if err != nil {
		return err
	}
	shipped, err := os.ReadFile(filepath.Join(src, content, maskedSPV))
	if err != nil {
		return err
	}
	for _, name := range foliageProbes {
		frag, spv := filepath.Join(out, name+".frag"), filepath.Join(out, name+".spv")
		if err := os.WriteFile(frag, []byte(shaders[name]), 0644); err != nil {
			return err
		}
		for _, cmd := range []*exec.Cmd{
			exec.Command("glslc", "-O", "-DMASKED", "-I", filepath.Join(dir, "src"), frag, "-o", spv),
			exec.Command("spirv-val", spv),
		} {
			if log, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("%s: %w\n%s", cmd, err, log)
			}
		}
		if name == "control" {
			b, err := os.ReadFile(spv)
			if err != nil {
				return err
			}
			if !bytes.Equal(b, shipped) {
				return fmt.Errorf("compiled control differs from shipped masked shader")
			}
		}
	}
	return nil
}

const (
	schedule = "occlusion_schedule.go"
	drawFile = "gpu_device_drawing_vulkan.go"
	pipeline = "shader_pipeline_vulkan.go"
	masked   = `renderPass.construction.Name == "opaque" && shader.data.Fragment == "pbr_masked.frag.spv"`
	draw     = "g.renderInstanceRange(cmd, groups, shader, push, view, layerMask, 0, 0)"
)

func geometryVariants(src string) (map[string]map[string]string, error) {
	edit := func(file, old, replacement string) (string, error) {
		s, err := readSource(filepath.Join(src, "rendering", file))
		if err != nil {
			return "", err
		}
		return replaceOnce(s, old, replacement)
	}
	previous, err := edit(schedule, " && s.revision == k.revision", "")
	if err != nil {
		return nil, err
	}
	skip, err := edit(drawFile, draw, "if "+masked+" { continue }\n"+draw)
	if err != nil {
		return nil, err
	}
	// Preserve transforms and clipping, but miss every pixel center. Keep the
	// viewport at a stable address to avoid an allocation per idle frame.
	tiny, err := edit(drawFile, draw, `tiny := `+masked+`
 if tiny { vk.CmdSetViewport(cmd, 0, 1, &tinyProbeViewport) }
 `+draw+`
 if tiny { vk.CmdSetViewport(cmd, 0, 1, &renderPass.activeSecondaryCommand().viewport) }`)
	if err != nil {
		return nil, err
	}
	tiny += "\nvar tinyProbeViewport = vk.Viewport{Width: 0.25, Height: 0.25, MaxDepth: 1}\n"
	const marker = "multisampling := vk.PipelineMultisampleStateCreateInfo{"
	discard, err := edit(pipeline, marker, "if "+masked+" { rasterizer.RasterizerDiscardEnable = boolToVkBool(true) }\n"+marker)
	if err != nil {
		return nil, err
	}
	return map[string]map[string]string{
		"control": {schedule: previous}, "tiny": {schedule: previous, drawFile: tiny},
		"discard": {schedule: previous, pipeline: discard}, "skip": {schedule: previous, drawFile: skip},
		"cut": {}, "attrib": {schedule: previous}, "cutattrib": {},
	}, nil
}

func attributionBuild(name string) bool { return name == "attrib" || name == "cutattrib" }

func buildGeometry(src, out string, run func(*exec.Cmd) error) error {
	if err := freshDir(out, src); err != nil {
		return err
	}
	variants, err := geometryVariants(src)
	if err != nil {
		return err
	}
	for _, name := range geometryBuilds {
		files := make(map[string]string)
		for file, body := range variants[name] {
			generated := filepath.Join(out, name+"-"+file)
			if err := os.WriteFile(generated, []byte(body), 0644); err != nil {
				return err
			}
			files[filepath.Join(src, "rendering", file)] = generated
		}
		overlay := filepath.Join(out, name+".json")
		if err := writeJSON(overlay, map[string]any{"Replace": files}); err != nil {
			return err
		}
		tags := "debug,editor,filedrop,rawsrc"
		if attributionBuild(name) {
			tags += ",jungleprofile"
		}
		cmd := exec.Command("go", "build", "-tags="+tags, "-overlay="+overlay, "-o", filepath.Join(out, name+".exe"), "./")
		cmd.Dir = src
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		fmt.Println("Building", name)
		if err := run(cmd); err != nil {
			return fmt.Errorf("build %s: %w", name, err)
		}
	}
	return nil
}
