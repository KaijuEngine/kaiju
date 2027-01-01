// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/localization"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type previewMotion struct {
	rig          *authoring.StudioRig
	palette      *authoring.StudioPalette
	clips        []authoring.StudioClip
	key, warning string
	playing      bool
	speed        float64
	slider       func(float64)
}

func (m *previewMotion) pose() authoring.StudioPose {
	if m.palette != nil {
		return m.palette.Pose
	}
	return authoring.StudioPose{}
}

func (m *previewMotion) sample(ed editor_workspace.WorkspaceEditorInterface, id string, mesh *rendering.Mesh, pose authoring.StudioPose) error {
	if pose == (authoring.StudioPose{}) {
		m.palette = nil
		return nil
	}
	var skin *rendering.SkinnedShaderDataHeader
	model := matrix.Mat4Identity()
	if pose.Stage {
		manager := ed.StageView().Manager()
		if id != "selected" || !manager.HasSelection() || manager.LastSelected().StageData.Mesh != mesh {
			return errors.New("choose Selected with an active Stage character")
		}
		selected := manager.LastSelected()
		if selected.StageData.ShaderData != nil {
			skin = selected.StageData.ShaderData.SkinningHeader()
		}
		model = selected.Transform.WorldMatrix()
	}
	next, err := pose.Freeze(m.rig, skin, model)
	if err != nil {
		return err
	}
	// Retain the snapshot identity when Stage is paused. Never mutate a
	// palette that may already be on its way to a diagnostic worker.
	if m.palette == nil || pose != m.palette.Pose || !slices.Equal(next.Joints, m.palette.Joints) {
		m.palette = next
	}
	return nil
}

func (m *previewMotion) duration() float64 {
	for _, clip := range m.clips {
		if clip.Name == m.pose().Clip {
			return clip.Duration
		}
	}
	return 0
}

func (p *studioPreview) place(s *previewSample, offset matrix.Vec3, size matrix.Float) {
	model := sampleModel(p.shape, offset, size)
	s.data.SetModel(model)
	if skin := s.data.SkinningHeader(); skin != nil {
		if palette := p.motion.palette; palette != nil {
			if err := authoring.StudioBindPose(skin, palette.Joints, model); err != nil {
				p.status = err.Error()
			}
		}
	}
}

func (p *studioPreview) setStudy(shadows, hideGround bool) error {
	if p.shadows == shadows && p.hideGround == hideGround {
		return nil
	}
	oldShadow, oldGround := p.shadows, p.hideGround
	p.shadows, p.hideGround = shadows, hideGround
	if err := p.createFloor(); err != nil {
		p.shadows, p.hideGround = oldShadow, oldGround
		return err
	}
	if p.onChange != nil {
		p.onChange()
	}
	return nil
}

func (w *Workspace) changePose(pose authoring.StudioPose, play bool) {
	p := &w.preview
	changingVariant := (p.motion.palette != nil) != (pose != (authoring.StudioPose{}))
	if changingVariant && p.pinned != nil {
		w.status(w.messages().Label("editor.material.help.poseCompare", "Release Compare before switching between rigid and animated poses."))
		w.refresh()
		return
	}
	if err := p.motion.sample(w.ed, p.meshID, p.shape, pose); err != nil {
		w.report(err)
		w.refresh()
		return
	}
	p.motion.playing = play
	if changingVariant {
		w.requestPreview()
	}
	w.refresh()
}

func (w *Workspace) updateMotion(dt float64) {
	p := &w.preview
	m := &p.motion
	// Pin both preview meshes to the exact pose that produced this atlas
	// cell. The audition playhead must not advance while the atlas is paused.
	if w.inspector == "explore" && w.exploration.tool == "Quality" && m.palette != nil && p.shape != nil {
		if candidate := w.previewSource(); candidate.IsAlternative() {
			r := candidate.Quality.Recipe
			if r.Clip != "" && r.Mesh == p.replayMesh() && m.pose().Clip == r.Clip {
				pose := authoring.StudioPose{Clip: r.Clip, Time: r.FrameTime(r.PlaybackFrame(w.exploration.clock)), Loop: r.LoopClip, RootMotion: r.RootMotion}
				if pose != m.pose() {
					if err := m.sample(w.ed, p.meshID, p.shape, pose); err != nil {
						w.report(err)
					}
				}
				return
			}
		}
	}
	if !m.playing || w.IsBlurred || w.surfaceTool() || w.diagnostics.cancel != nil || p.pending != nil {
		return
	}
	pose := m.pose()
	if !pose.Stage {
		duration := m.duration()
		pose.Time += dt * m.speed
		if pose.Time >= duration {
			if pose.Loop && duration > 0 {
				pose.Time = math.Mod(pose.Time, duration)
			} else {
				pose.Time = duration
				m.playing = false
				w.refresh()
			}
		}
	}
	if err := m.sample(w.ed, p.meshID, p.shape, pose); err != nil {
		m.playing = false
		w.report(err)
		w.refresh()
		return
	}
	if m.slider != nil && w.inspector == "explore" && w.exploration.tool == "Audition" {
		m.slider(pose.Time)
	}
}

func (w *Workspace) motionPanel(r controls) {
	p := &w.preview
	m := &p.motion
	m.slider = nil
	r.heading(r.w.messages().Label("editor.material.controls.shadowStudy", "Shadow study"))
	r.check(r.w.messages().Label("editor.material.controls.checkerGround", "Checker ground"), w.messages().Label("editor.material.help.checker", "Show a checkered ground plane under the preview mesh to make shadows and scale easier to see."), !p.hideGround, func(v bool) { w.report(p.setStudy(p.shadows, !v)) })
	r.check(r.w.messages().Label("editor.lighting.directional", "Directional shadows"), w.messages().Label("editor.material.help.shadows", "Preview shadows from a directional light in local lighting rigs. The saved Cast shadows option is independent."), p.shadows, func(v bool) {
		if p.pinned != nil {
			w.status(w.messages().Label("editor.material.help.compareShadow", "Release Compare before changing shadow variants."))
			w.refresh()
			return
		}
		w.report(p.setStudy(v, p.hideGround))
	})
	if p.shadows {
		if rigs[p.rig] == "Stage" {
			r.hint(w.messages().Label("editor.material.help.stageLights", "Stage uses its own lights. Choose a local rig for isolated shadows."))
		} else if materials.IsBlended(w.state.Blend) {
			r.hint(w.messages().Label("editor.material.help.receive", "Transparent and additive materials can receive PBR shadows but cannot cast a solid silhouette."))
		} else {
			r.hint(w.messages().Label("editor.material.help.cast", "Preview only. Enable Cast shadows on the material to publish this behavior."))
		}
	}
	r.heading(r.w.messages().Label("editor.material.controls.characterPose", "Character pose"))
	if m.rig == nil {
		if m.warning != "" {
			r.hint(w.diagnostic(m.warning))
		} else {
			r.hint(w.messages().Label("editor.material.help.rig", "Choose a rigged project mesh or select a Stage character."))
		}
		return
	}
	pose := m.pose()
	if skipped := m.rig.UnsupportedClips(); len(skipped) > 0 {
		r.hint(r.w.messages().Label("editor.material.controls.missingCubicTangents", "Missing cubic tangents · ") + strings.Join(skipped, ", "))
	}
	options := []string{"Rest pose"}
	if p.meshID == "selected" {
		options = append(options, "Stage pose")
	}
	for _, c := range m.clips {
		options = append(options, "Clip · "+c.Name)
	}
	current := options[0]
	if pose.Stage {
		current = "Stage pose"
	} else if pose.Clip != "" {
		current = "Clip · " + pose.Clip
	}
	r.chooseFixed(r.w.messages().Label("editor.material.controls.source", "Source"), w.messages().Label("editor.material.help.source", "Choose the pose used to preview this rigged mesh, including available animation clips and the selected Stage pose."), options, current, func(name string) {
		switch name {
		case "Rest pose":
			w.changePose(authoring.StudioPose{}, false)
		case "Stage pose":
			w.changePose(authoring.StudioPose{Stage: true}, true)
		default:
			if clip, ok := strings.CutPrefix(name, "Clip · "); ok {
				w.changePose(authoring.StudioPose{Clip: clip, Loop: true}, true)
			}
		}
	})
	if pose.Stage {
		r.check(r.w.messages().Label("editor.material.controls.followStagePose", "Follow Stage pose"), w.messages().Label("editor.material.help.follow", "Keep the preview synchronized with the selected character in Stage. Turn off to hold the current pose."), m.playing, func(v bool) { m.playing = v })
		return
	}
	if pose.Clip == "" {
		return
	}
	duration := m.duration()
	r.labeledSlider(w.messages().FormatLabel("editor.material.more.time", "Clip time · {seconds} s", localization.Args{"seconds": fmt.Sprintf("%.3f", duration)}), w.messages().Label("editor.material.help.seek", "Seek to this time in seconds from the start of the animation clip and pause on the sampled pose."), matrix.Float(pose.Time), 0, matrix.Float(duration), false, func(v matrix.Float, drag bool) {
		q := m.pose()
		q.Time = float64(v)
		m.playing = false
		if err := m.sample(w.ed, p.meshID, p.shape, q); err != nil {
			w.report(err)
		}
		if !drag {
			w.refresh()
		}
	})
	row := r.root.Children[len(r.root.Children)-1]
	if duration > 0 {
		m.slider = func(t float64) {
			row.Children[0].UI.ToSlider().SetValueWithoutEvent(float32(t / duration))
			if input := row.Children[1].UI.ToInput(); !input.IsFocused() {
				input.SetTextWithoutEvent(fmt.Sprintf("%.3f", t))
			}
		}
	}
	play := "Play"
	if m.playing {
		play = "Pause"
	}
	r.pair(w.messages().Label("editor.material.help.play", "Play or pause the animation on the preview mesh. Rewind returns to the first frame and pauses."), play, func() {
		q := m.pose()
		if !m.playing && q.Time >= duration {
			q.Time = 0
		}
		w.changePose(q, !m.playing)
	}, "Rewind", func() { q := m.pose(); q.Time = 0; w.changePose(q, false) })
	r.check(r.w.messages().Label("editor.material.controls.loop", "Loop"), w.messages().Label("editor.material.help.repeat", "Repeat the animation from the beginning when the preview reaches the end of the clip."), pose.Loop, func(v bool) { q := m.pose(); q.Loop = v; w.changePose(q, m.playing) })
	r.check(r.w.messages().Label("editor.material.controls.rootMotion", "Root motion"), w.messages().Label("editor.material.help.previewRoot", "Include the animated root's movement in the preview pose. Turn off to keep the animation in place."), pose.RootMotion, func(v bool) { q := m.pose(); q.RootMotion = v; w.changePose(q, m.playing) })
	r.labeledSlider(r.w.messages().Label("editor.matControls.speed", "Playback speed"), w.messages().Label("editor.material.help.speed", "Multiplies the clip playback rate. A value of 1 plays at the original speed and 2 plays twice as fast."), matrix.Float(m.speed), .1, 3, false, func(v matrix.Float, _ bool) { m.speed = float64(v) })
	r.hint(w.messages().Label("editor.material.help.fixedPose", "Inspect, Sculpt and Paint hold this pose for exact surface sampling."))
}

func (p *studioPreview) replayMesh() string {
	if p.meshID == "selected" {
		if p.motion.key != "" {
			return p.motion.key
		}
		return p.shape.Key()
	}
	return p.meshID
}

func (w *Workspace) studyFrame(s ms.State, width, height int) (automation.StudioFrame, error) {
	p := &w.preview
	rig := []string{"studio", "daylight", "night", "studio"}[p.rig]
	f, err := automation.StudioEvaluationFrame(s, width, height, p.replayMesh(), w.exploration.clock, rig, p.exposure)
	if err != nil {
		return f, err
	}
	if p.camera != nil {
		f.Eye, f.At, f.Up = p.camera.Position(), p.camera.LookAt(), p.camera.Up()
		f.Near, f.Far = matrix.Float(p.camera.NearPlane()), matrix.Float(p.camera.FarPlane())
	}
	if !w.exploration.frozen && w.exploration.tool != "Quality" {
		f.Time = matrix.Float(w.Host.Runtime())
	}
	f.Palette = p.motion.palette
	f.Board = !p.hideGround
	f.Lighting = authoring.StudioRigLighting(p.shadows)
	f.Lighting.Reflections.Map = p.panorama
	f.Sky, err = authoring.StudioEnvironment(rig, p.exposure, p.azimuth)
	return f, err
}
