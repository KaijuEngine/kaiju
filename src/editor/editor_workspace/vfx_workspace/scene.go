package vfx_workspace

import (
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

type scenePreview struct {
	entity string
	joint  int32
	pose   matrix.Mat4
	volume bool
	wire   volumeWire
}

const (
	environmentEmpty = "empty"
	environmentFloor = "floor"
	environmentAuto  = "auto"
	environmentStage = "stage"
)

// Following a source samples its transform independently of the preview backdrop.
func (w *Workspace) showStage() bool {
	return w.environment == environmentStage && !w.gallery.open
}

func (w *Workspace) setEnvironment(environment string) {
	w.environment = environment
	w.element("previewEnvironment").UI.ToSelect().PickOptionByLabelWithoutEvent(environment)
	w.floor.failed = false
	w.syncFloor()
}

func (w *Workspace) sceneFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"showVolume": func(*document.Element) {
			w.setVolume(!w.scene.volume)
		},
		"followStage": func(*document.Element) {
			m := w.ed.StageView().Manager()
			if !m.HasSelection() {
				w.message(w.Host.Messages.Label("editor.vfx.selectAnEntityInStageFirst", "Select an entity in Stage first"))
				return
			}
			joint := strings.TrimSpace(w.element("previewJoint").UI.ToInput().Text())
			if err := w.PreviewContext(m.LastSelected().StageData.Description.Id, joint, w.scene.volume); err != nil {
				w.fail(err)
			}
		},
		"detachStage": func(*document.Element) {
			w.player.moving = false
			w.detachStage()
			w.frameEffect()
		},
	}
}

func stagePose(e *editor_stage_manager.StageEntity, joint int32) (matrix.Mat4, error) {
	if e == nil || e.IsDeleted() || e.IsDestroyed() {
		return matrix.Mat4{}, localization.Errorf("stage preview entity is unavailable")
	}
	if joint < 0 {
		return e.Transform.WorldMatrix(), nil
	}
	if data := e.StageData.ShaderData; data != nil {
		if skin := data.SkinningHeader(); skin != nil {
			if b := skin.FindBone(joint); b != nil {
				return b.Transform.WorldMatrix(), nil
			}
		}
	}
	return matrix.Mat4{}, localization.Errorf("selected entity has no animated joint %d", joint)
}

// PreviewContext follows a source without changing the environment.
func (w *Workspace) PreviewContext(id, joint string, volume bool) error {
	return w.PreviewContextWithEnvironment(id, joint, volume, "")
}

// PreviewContextWithEnvironment validates the source and environment together
// before updating the preview. The stage entity is never reparented or edited.
func (w *Workspace) PreviewContextWithEnvironment(id, joint string, volume bool, environment string) error {
	if w.model == nil || w.capture != nil || w.gallery.open || w.IsBlurred || w.scene.wire.drag != nil {
		return localization.Errorf("return to the working VFX preview first")
	}
	switch environment {
	case "", environmentEmpty, environmentFloor, environmentAuto, environmentStage:
	default:
		return localization.Errorf("VFX environment must be empty, floor, auto or stage")
	}
	if id == "" {
		if joint != "" {
			return localization.Errorf("a joint requires a stage entity")
		}
		if w.scene.entity != "" || w.player.moving {
			w.player.moving = false
			w.detachStage()
			w.frameEffect()
		}
	} else {
		j := int64(-1)
		if joint != "" {
			n, err := strconv.ParseInt(joint, 10, 32)
			if err != nil || n < 0 {
				return localization.Errorf("enter a nonnegative joint ID")
			}
			j = n
		}
		e, _ := w.ed.StageView().Manager().EntityById(id)
		pose, err := stagePose(e, int32(j))
		if err != nil {
			return err
		}
		w.endComparison()
		w.scene.entity, w.scene.joint, w.scene.pose = id, int32(j), pose
		w.origin = pose.ExtractPosition()
		w.player.sourcePose = &w.scene.pose
		w.player.moving = false
		w.player.rewind()
		w.frameEffect()
		w.message(w.Host.Messages.FormatLabel("editor.vfx.status.following", "Following {name}", localization.Args{"name": e.Name()}))
	}
	w.element("previewJoint").UI.ToInput().SetTextWithoutEvent(joint)
	w.setVolume(volume)
	if environment != "" {
		w.setEnvironment(environment)
	}
	return nil
}

func (w *Workspace) detachStage() {
	w.endComparison()
	w.scene.entity = ""
	w.scene.joint = -1
	w.player.sourcePose = nil
	w.origin = matrix.Vec3{}
	w.player.rewind()
	w.message(w.Host.Messages.Label("editor.vfx.previewAtWorldOrigin", "Preview at world origin"))
}

func (w *Workspace) followStage() {
	if w.scene.entity == "" {
		return
	}
	if w.player.moving {
		w.detachStage()
		w.frameEffect()
		return
	}
	e, _ := w.ed.StageView().Manager().EntityById(w.scene.entity)
	pose, err := stagePose(e, w.scene.joint)
	if err != nil {
		w.detachStage()
		w.frameEffect()
		w.fail(err)
		return
	}
	w.scene.pose = pose
	w.origin = pose.ExtractPosition()
}

func (w *Workspace) setVolume(on bool) {
	w.scene.volume = on
	label := w.Host.Messages.Label("editor.vfx.showVolume", "Show volume")
	if on {
		label = w.Host.Messages.Label("editor.vfx.hideVolume", "Hide volume")
		w.message(w.Host.Messages.Label("editor.vfx.dragToMoveShiftDragTo", "Drag to move. Shift + drag to resize."))
	} else {
		w.clearVolume()
	}
	w.element("showVolume").InnerLabel().SetText(label)
}
