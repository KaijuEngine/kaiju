// Copyright (c) 2015-present Brent Farris. MIT License.
package stage_workspace

import (
	"context"
	"log/slog"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/ui/markup/document"
)

func (dui *WorkspaceDetailsUI) resetGI(mesh string) {
	if dui.doc == nil {
		return
	}
	if block, ok := dui.doc.GetElementById("detailsGIBlock"); ok {
		block.UI.SetVisibility(mesh != "")
		block.SetAttribute("title", block.UI.Host().Messages.Label("editor.stage.giBlock", "Check how this mesh participates in a bake. Add a GI Contribution component to override automatic classification."))
		field, _ := dui.doc.GetElementById("detailsGI")
		field.SetAttribute("title", field.UI.Host().Messages.Label("editor.stage.giField", "Check participation and sample the material inputs on a static mesh."))
		field.InnerLabel().SetText(field.UI.Host().Messages.Label("editor.contribute", "Check contribution"))
	}
}

// Resolve on request because clips on other roots can drive this entity.
// Selection changes should not require loading every animation in the Stage.
func (dui *WorkspaceDetailsUI) inspectGI(field *document.Element) {
	sel := dui.selection()
	if len(sel) != 1 {
		return
	}
	w := dui.workspace.Value()
	d := authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache(), Stage: w.stageView.Manager().Snapshot()}
	classes, err := d.GIClassifications(context.Background())
	block, _ := dui.doc.GetElementById("detailsGIBlock")
	if err != nil {
		slog.Warn("Could not inspect GI contribution", "error", err)
		field.InnerLabel().SetText(field.UI.Host().Messages.Label("editor.stage.checkFailed", "Check failed"))
		block.SetAttribute("title", err.Error())
		field.SetAttribute("title", err.Error())
		return
	}
	for _, c := range classes {
		if c.ID == sel[0].StageData.Description.Id {
			label := c.Mode + " (" + c.Reason + ")"
			field.InnerLabel().SetText(label)
			detail := label + ". Click to recheck. Add a GI Contribution component to override automatic classification."
			if c.Mode == "static" {
				sample, err := d.InspectGIInstance(context.Background(), c.ID)
				if err != nil {
					detail += "\n" + err.Error()
				} else {
					detail += "\n" + sample.Summary()
				}
			}
			block.SetAttribute("title", detail)
			field.SetAttribute("title", detail)
			return
		}
	}
}
