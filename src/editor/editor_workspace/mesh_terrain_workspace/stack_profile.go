package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"strconv"

	"kaijuengine.com/editor/editor_stage_manager"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

type stackProfile struct {
	Bounds *matrix.Vec3MinMax `json:"bounds,omitempty"`
	Offset int                `json:"offset"`
	Total  int                `json:"total"`
	Rows   []mt.BuildMeasure  `json:"rows"`
}

func (w *Workspace) stageSelectionBounds() (*matrix.Vec3MinMax, error) {
	stage := w.ed.StageView()
	if stage == nil || stage.Manager() == nil || len(stage.Manager().Selection()) == 0 {
		return nil, errors.New("select one or more Stage objects first")
	}
	manager := stage.Manager()
	canonical := publish.RootID(w.session.Doc.ID)
	var root *editor_stage_manager.StageEntity
	for _, selected := range manager.Selection() {
		for e := selected; e != nil; e = editor_stage_manager.EntityToStageEntity(e.Parent) {
			if !publish.IsRootID(canonical, e.StageData.Description.Id) {
				continue
			}
			if root != nil && root != e {
				return nil, errors.New("select objects from a single placement of this terrain")
			}
			root = e
			break
		}
	}
	// Standalone markers still use the original terrain's coordinate space.
	if root == nil {
		root, _ = manager.EntityById(canonical)
	}
	b := manager.SelectionBounds()
	if root != nil {
		b = b.Transform(root.Transform.InverseWorldMatrix())
	}
	return &matrix.Vec3MinMax{Min: b.Min(), Max: b.Max()}, nil
}

func (w *Workspace) profileStack(action string) error {
	if w.preview != nil || w.terrainInteracting() {
		return errors.New("finish the active preview or interaction before profiling")
	}
	var bounds *matrix.Vec3MinMax
	offset := 0
	switch action {
	case "clearProfile":
		w.stackProfile = nil
		w.show("profilePanel", false)
		return nil
	case "profileLoad":
		i := selected(w.el("profileRows"))
		if w.stackProfile == nil || i < 0 || i >= len(w.stackProfile.Rows) {
			return errors.New("choose a profiled operation")
		}
		r := w.stackProfile.Rows[i]
		w.session.Active, w.operation = r.Layer-1, r.Operation-1
		w.showLayers()
		return w.operationAction("load")
	case "profilePrevious", "profileNext":
		p := w.stackProfile
		if p == nil {
			return errors.New("profile the stack first")
		}
		offset, bounds = p.Offset-pageSize, p.Bounds
		if action == "profileNext" {
			offset = p.Offset + pageSize
		}
		if offset < 0 || offset >= p.Total {
			return errors.New("no further profile page")
		}
	case "profileSelection":
		var err error
		bounds, err = w.stageSelectionBounds()
		if err != nil {
			return err
		}
	case "profileStack":
	default:
		return errors.New("unknown profile action")
	}
	rows, total, err := w.session.ProfileOperations(bounds, offset, pageSize)
	if err != nil {
		return err
	}
	w.stackProfile = &stackProfile{Bounds: bounds, Offset: offset, Total: total, Rows: rows}
	w.show("profilePanel", true, "group")
	picker := w.el("profileRows").UI.ToSelect()
	picker.ClearOptions()
	stack := w.session.LayerStack()
	for i, r := range rows {
		op := stack[r.Layer-1].Layer.Operations[r.Operation-1]
		name := op.Label
		if name == "" {
			name = terrainLabel(w.messages(), tool(op.Tool).Name)
		}
		picker.AddOption(w.messages().FormatLabel("editor.terrain.report.profile", "{id}   {name}   {time} ms   {n} sections", localization.Args{"id": fmt.Sprintf("%d.%d", r.Layer, r.Operation), "name": name, "time": fmt.Sprintf("%.2f", r.Milliseconds), "n": len(r.Sections)}), strconv.Itoa(i))
	}
	if len(rows) == 0 {
		w.label("profileCount", w.messages().Label("editor.terrain.noMatchingOperations", "No matching operations"))
	} else {
		picker.PickOptionWithoutEvent(0)
		w.label("profileCount", w.messages().FormatLabel("editor.terrain.operationsFirstToLastOfTotal", "Operations {first} to {last} of {total}", localization.Args{"first": offset + 1, "last": offset + len(rows), "total": total}))
	}
	return nil
}
