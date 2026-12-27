package automation

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/automation/mcp"
)

// Ready means the session can accept this target, given its required inputs.
// It does not promise that a particular asset, job or graphics device exists.
func (b *batch) discoverCapture(name string, args Args) (any, error) {
	state := Args{}
	if b.live {
		raw, err := b.a.Invoke(b.ctx, "editor.state", nil)
		if err != nil {
			return nil, err
		}
		var ok bool
		if state, ok = raw.(Args); !ok {
			return nil, errors.New("editor state unavailable")
		}
	}
	targets := b.captureTargets(state)
	if name == "editor.state" {
		state["captures"] = targets
		return state, nil
	}
	if key, exists := args["target"]; exists {
		target, _ := key.(string)
		if t, ok := targets[target]; ok {
			return t, nil
		}
		return nil, fmt.Errorf("unknown capture target %q for this session", target)
	}
	return targets, nil
}

func (b *batch) captureTargets(state Args) Args {
	targets := Args{}
	add := func(name, fields string, ready bool, setup string) Args {
		keys := strings.Fields("target " + fields)
		entry := Args{"target": name, "fields": keys, "types": mcp.CaptureFieldTypes(keys), "ready": ready}
		if setup != "" {
			entry["setup"] = setup
		}
		targets[name] = entry
		return entry
	}
	const scene = "width height camera eye lookAt variation time"
	const production = scene + " frames settle"
	responseFields := strings.Fields("target states path id variation mesh columns width height eye lookAt rig exposure time pose shadows ground settle revision")
	responseSheet := Args{"fields": responseFields, "types": mcp.CaptureFieldTypes(responseFields), "required": []string{"states"}}
	const vfx = "time times columns width height span lookAt autoFrame layer solo moving trigger parameters yaw pitch studio exposure variation shots flipbook temporal"
	add("compression", "id width height parameters mesh eye lookAt camera time", true, "Select a texture id. parameters accepts target, view, split, mip, format, scene and changes.")
	add("production", production, true, "")
	add("motion_review", "name width height time times columns", true, "Use motion.list and motion.probe first. Decode frames from an exported video by name.")
	fields := "width height time times columns"
	if b.live {
		fields += " against"
	}
	add("motion", fields, b.motionDraft != nil || b.motionPreview != nil, "Use motion.draw or motion.open first. Sample the playhead, an absolute time or a sheet of up to 16 times. In the editor, execute motion.current before editing and use against='current' for up to 8 before/after pairs.")
	add("animation", "width height camera eye lookAt time times columns variation against shared againstShared frames settle id path owner links isolated revision", true, "Use animation.preview first, or supply a .kanim path or id and a Stage owner. Use times for a sheet and against to compare. Names prefer private, then shared. Force a scope with shared=true or false. Override it for the comparison with againstShared.")
	add("ui", "path variation scenario suiteRevision image against revision data width height dpr time backdrop settle", true, "Use ui.preview, a variation or pass a .kui path.")["hasPreview"] = b.uiPreview.doc != nil
	if !b.live {
		add("navigation", "width height", true, "Top-down Stage diagnostics. Configure with navigation.overlay first. Use target viewport in a live editor.")
		for _, target := range []string{"geometry", "material", "depth", "normals", "wireframe", "object_ids", "lighting"} {
			add(target, scene, true, "")
		}
		add("viewport", production, true, "")
		add("studio", "variation mesh width height eye lookAt frames settle rig exposure revision time overdraw pose shadows ground shots columns states", b.studio.preview.State.Doc.Version != 0 || len(b.studio.variants) > 0, "Use material.preview or a named material variation. See responseSheet for states with a material path or id.")["responseSheet"] = responseSheet
		add("vfx", vfx+" path id transparent", true, "Use vfx.preview, a variation, path or asset ID.")
		return targets
	}
	add("editor", "settle", true, "")
	add("window", "settle", true, "")
	add("viewport", "settle", state["viewportReady"] == true, "Open Stage, Lighting or Animation with a visible viewport.")["workspaces"] = []string{"stage", "lighting", "animation"}
	add("camera_preview", "settle", state["cameraReady"] == true, "Select a Stage camera or call kaiju.viewport.camera{width=1280,height=720}.")["workspaces"] = []string{"stage"}
	add("terrain", "settle", state["workspace"] == "mesh-terrain" && state["previewReady"] == true, "Open the Terrain tab with a visible surface. Finish the current stroke and wait for the preview. Uses the preview size and display mode.")["workspaces"] = []string{"mesh-terrain"}
	studio := add("studio", "settle revision overdraw states", state["workspace"] == "material" && state["previewReady"] == true, "Use material.preview and wait for a live preview. Dimensions come from the view. See responseSheet for offscreen captures with states.")
	studio["workspaces"] = []string{"material"}
	studio["responseSheet"] = responseSheet
	add("vfx", vfx+" overdraw qualityPercent resolution profileFrames gpuBudgetMs maxError settle", state["workspace"] == "vfx" && state["previewReady"] == true, "Preview an effect in VFX.")["workspaces"] = []string{"vfx"}
	job := add("playtest", "jobId checkpoint checkpoints columns against maxError", b.p.Save && b.p.Build && b.p.Launch && state["playtestAllowed"] != false, "Use playtest.results.captures for the final frame, a checkpoint or a labeled sheet. With checkpoints, use columns or compare against another jobId with optional maxError.")
	job["required"] = []string{"jobId"}
	job["requires"] = []string{"save", "build", "launch"}
	return targets
}
