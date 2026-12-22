/******************************************************************************/
/* stage_workspace_details_ui.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"weak"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_overlay/color_picker"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	motionComponent "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

type transformKind int

const (
	transformPos transformKind = iota
	transformRot
	transformScale
)

type copyPasteKind int

const copyPasteDataAttr string = "data-copypaste"

const (
	entityPosition copyPasteKind = iota
	entityRotation
	entityScale
	entityName
)

var copyPasteStrToKindMap = map[string]copyPasteKind{
	"entityPosition": entityPosition,
	"entityRotation": entityRotation,
	"entityScale":    entityScale,
	"entityName":     entityName,
}

// Split property labels at word boundaries without breaking acronyms or
// changing the field names used by bindings and history.
var propertyWordBoundary = regexp.MustCompile(`([a-z])([A-Z])`)

var fieldMap = map[copyPasteKind]reflect.Kind{
	entityPosition: reflect.TypeFor[matrix.Vec3]().Kind(),
	entityRotation: reflect.TypeFor[matrix.Vec3]().Kind(),
	entityScale:    reflect.TypeFor[matrix.Vec3]().Kind(),
	entityName:     reflect.TypeFor[string]().Kind(),
}

type WorkspaceDetailsUI struct {
	motionPreview              motionPreview
	workspace                  weak.Pointer[StageWorkspace]
	doc                        *document.Document
	detailsArea                *document.Element
	detailsBody                *document.Element
	detailsEmpty               *document.Element
	renderingGroup             *document.Element
	pinButton                  *document.Element
	pinned                     *editor_stage_manager.StageEntity
	detailsName                *document.Element
	detailsPosX                *document.Element
	detailsPosY                *document.Element
	detailsPosZ                *document.Element
	detailsRotX                *document.Element
	detailsRotY                *document.Element
	detailsRotZ                *document.Element
	detailsScaleX              *document.Element
	detailsScaleY              *document.Element
	detailsScaleZ              *document.Element
	detailsMultiSelect         *document.Element
	extensionGroup             *document.Element
	extensionRows              *document.Element
	detailsMesh                *document.Element
	detailsMaterial            *document.Element
	shaderInstanceData         *document.Element
	detailsEntityDataTable     *document.Element
	shaderInstanceDataList     *document.Element
	boundEntityDataList        *document.Element
	entityDataSelectorOverlay  *document.Element
	entityDataSearch           *document.Element
	entityDataList             *document.Element
	entityDataListTemplate     *document.Element
	boundEntityDataTemplate    *document.Element
	shaderInstanceDataTemplate *document.Element
	propertyDraw               *rendering.PropertyDrawInstance
	propertyRevision           uint64
	propertyEdit               *detailsDataChangeHistory
	propertyInput              *document.Element
	TargetedElementValueReload map[reflect.Value]func()
	copiedEntityData           weak.Pointer[entity_data_binding.EntityDataEntry]
	copiedAttribute            any
	previousPosition           matrix.Vec3
	previousRotation           matrix.Vec3
	previousScale              matrix.Vec3
}

func (dui *WorkspaceDetailsUI) setupFuncs() map[string]func(*document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setupFuncs").End()
	return map[string]func(*document.Element){
		"togglePropertyGroup": func(title *document.Element) {
			rows := title.Parent.Value().Parent.Value().Children[1]
			closed := rows.UI.IsActive()
			rows.UI.SetVisibility(!closed)
			arrow := "\ue5cf"
			if closed {
				arrow = "\ue5cc"
			}
			title.Children[0].InnerLabel().SetText(arrow)
		},
		"pinDetails": func(*document.Element) {
			if dui.pinned != nil {
				dui.unpin()
			} else if sel := dui.selection(); len(sel) == 1 {
				dui.pinned = sel[0]
				dui.extensionGroup.UI.Hide()
				dui.doc.SetElementClasses(dui.pinButton, "icon", "active")
			}
		},
		"openExtension": func(el *document.Element) {
			dui.workspace.Value().ed.Actions().OpenLuaExtension(el.Attribute("data-extension"))
		},
		"submitDetailsName":       dui.submitDetailsName,
		"setPosX":                 dui.setPosX,
		"setPosY":                 dui.setPosY,
		"setPosZ":                 dui.setPosZ,
		"copyAttribute":           dui.copyAttribute,
		"pasteAttribute":          dui.pasteAttribute,
		"setRotX":                 dui.setRotX,
		"setRotY":                 dui.setRotY,
		"setRotZ":                 dui.setRotZ,
		"setScaleX":               dui.setScaleX,
		"setScaleY":               dui.setScaleY,
		"setScaleZ":               dui.setScaleZ,
		"showEntityDataSelector":  dui.showEntityDataSelector,
		"closeEntityDataSelector": dui.closeEntityDataSelector,
		"searchEntityData":        dui.searchEntityData,
		"addEntityData":           dui.addEntityData,
		"changeData":              dui.changeData,
		"resetEffectParameter":    dui.resetEffectParameter,
		"pasteEntityDataAsNew":    dui.pasteEntityDataAsNew,
		"pasteEntityData":         dui.pasteEntityData,
		"previewAudio":            dui.previewAudio,
		"stopAudio":               func(*document.Element) { dui.workspace.Value().StopAudioPreview() },
		"copyEntityData":          dui.copyEntityData,
		"removeEntityData":        dui.removeEntityData,
		"showColorPicker":         dui.showColorPicker,
		"changeShaderData":        dui.changeShaderData,
		"clickSelectMesh":         dui.clickSelectMesh,
		"openMesh":                dui.openMesh,
		"meshIdDrop":              dui.meshIdDrop,
		"meshIdDragEnter":         dui.meshIdDragEnter,
		"meshIdDragExit":          dui.meshIdDragExit,
		"clickSelectMaterial":     dui.clickSelectMaterial,
		"openMaterial":            dui.openMaterial,
		"openMotion":              dui.openMotion,
		"openContent":             dui.openContent,
		"materialIdDrop":          dui.materialIdDrop,
		"materialIdDragEnter":     dui.materialIdDragEnter,
		"materialIdDragExit":      dui.materialIdDragExit,
		"clickSelectContentId":    dui.clickSelectContentId,
		"contentIdDrop":           dui.contentIdDrop,
		"contentIdDragEnter":      dui.contentIdDragEnter,
		"contentIdDragExit":       dui.contentIdDragExit,
		"clickSelectEntityId":     dui.clickSelectEntityId,
		"selectLinkedEntity":      dui.selectLinkedEntity,
		"clearEntityId":           dui.clearEntityId,
		"entityIdDrop":            dui.entityIdDrop,
		"entityIdDragEnter":       dui.entityIdDragEnter,
		"entityIdDragExit":        dui.entityIdDragExit,
		"onRightClick":            dui.onRightClick,
	}
}

func (dui *WorkspaceDetailsUI) setup(w *StageWorkspace) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setup").End()
	dui.workspace = weak.Make(w)
	dui.doc = w.detailsDoc
	dui.motionPreview.init(dui.doc)
	dui.TargetedElementValueReload = make(map[reflect.Value]func())
	dui.detailsArea, _ = dui.doc.GetElementById("detailsArea")
	dui.detailsBody, _ = dui.doc.GetElementById("detailsBody")
	dui.detailsEmpty, _ = dui.doc.GetElementById("detailsEmpty")
	dui.renderingGroup, _ = dui.doc.GetElementById("renderingGroup")
	dui.pinButton, _ = dui.doc.GetElementById("pinDetails")
	dui.detailsName, _ = dui.doc.GetElementById("detailsName")
	dui.detailsPosX, _ = dui.doc.GetElementById("detailsPosX")
	dui.detailsPosY, _ = dui.doc.GetElementById("detailsPosY")
	dui.detailsPosZ, _ = dui.doc.GetElementById("detailsPosZ")
	dui.detailsRotX, _ = dui.doc.GetElementById("detailsRotX")
	dui.detailsRotY, _ = dui.doc.GetElementById("detailsRotY")
	dui.detailsRotZ, _ = dui.doc.GetElementById("detailsRotZ")
	dui.detailsScaleX, _ = dui.doc.GetElementById("detailsScaleX")
	dui.detailsScaleY, _ = dui.doc.GetElementById("detailsScaleY")
	dui.detailsScaleZ, _ = dui.doc.GetElementById("detailsScaleZ")
	dui.detailsMultiSelect, _ = dui.doc.GetElementById("detailsMultiSelect")
	dui.extensionGroup, _ = dui.doc.GetElementById("extensionGroup")
	dui.extensionRows, _ = dui.doc.GetElementById("extensionRows")
	w.RefreshExtensionTools()
	dui.detailsMesh, _ = dui.doc.GetElementById("detailsMesh")
	dui.detailsMaterial, _ = dui.doc.GetElementById("detailsMaterial")
	dui.shaderInstanceData, _ = dui.doc.GetElementById("shaderInstanceData")
	dui.detailsEntityDataTable, _ = dui.doc.GetElementById("detailsEntityDataTable")
	dui.shaderInstanceDataList, _ = dui.doc.GetElementById("shaderInstanceDataList")
	dui.boundEntityDataList, _ = dui.doc.GetElementById("boundEntityDataList")
	dui.entityDataSelectorOverlay, _ = dui.doc.GetElementById("entityDataSelectorOverlay")
	dui.entityDataSearch, _ = dui.doc.GetElementById("entityDataSearch")
	dui.entityDataList, _ = dui.doc.GetElementById("entityDataList")
	dui.entityDataListTemplate, _ = dui.doc.GetElementById("entityDataListTemplate")
	dui.boundEntityDataTemplate, _ = dui.doc.GetElementById("boundEntityDataTemplate")
	dui.shaderInstanceDataTemplate, _ = dui.doc.GetElementById("shaderInstanceDataTemplate")
	man := w.stageView.Manager()
	man.OnEntitySelected.Add(dui.entitySelected)
	man.OnEntityDeselected.Add(dui.entityDeselected)
	// Applying a stage transaction also publishes this event for in-place
	// edits. The draw itself need not have changed for its values to change.
	man.OnEntityChangedParent.Add(func(e *editor_stage_manager.StageEntity) {
		if dui.propertyDraw != nil && e.StageData.ShaderData == dui.propertyDraw {
			if reload := dui.TargetedElementValueReload[reflect.ValueOf(dui.propertyDraw)]; reload != nil {
				reload()
			}
		}
	})
	man.OnEntitySpawn.Add(func(*editor_stage_manager.StageEntity) { dui.reloadTargetedValues() })
	man.OnEntityDestroy.Add(func(e *editor_stage_manager.StageEntity) {
		if e == dui.pinned {
			dui.unpin()
		}
		dui.reloadTargetedValues()
	})
	// Discovery may finish on a worker, or after the workspace was closed.
	host, doc := w.Host, weak.Make(dui.doc)
	pending := false // Only one retry chain, always reading the latest catalog.
	var refreshBindings func()
	refreshBindings = func() {
		if w.detailsDoc == nil || w.detailsDoc != doc.Value() {
			return
		}
		// Let a multi-frame load finish publishing its snapshot. Likewise,
		// let a focused input or modal commit its edit against the old rows.
		if man.CheckStageReady() == editor_stage_manager.ErrStageLoading ||
			(w.isOpen && (w.IsBlurred || w.CommonWorkspace.IsFocusedOnInput())) {
			host.RunNextFrame(refreshBindings)
			return
		}
		pending = false
		sel := dui.selection()
		reload := false
		for _, change := range man.RefreshBindings(w.ed.Project().EntityData()) {
			e, entry := change.Entity, change.Entry
			if change.Resolved {
				data_binding_renderer.Attached(entry, weak.Make(host), man, e)
				if man.IsSelected(e) {
					data_binding_renderer.ShowSpecific(entry, weak.Make(host), e)
				}
			} else {
				data_binding_renderer.Updated(entry, weak.Make(host), e)
			}
			if len(sel) == 1 && e == sel[0] {
				reload = true
			}
		}
		if reload {
			if w.isOpen {
				dui.reload()
			} else {
				// Opening Stage will recreate the rows against the new layout.
				clear(dui.TargetedElementValueReload)
			}
		}
	}
	refresh := func(_ []codegen.GeneratedType) {
		host.RunOnMainThread(func() {
			if w.detailsDoc != nil && w.detailsDoc == doc.Value() {
				dui.reloadDataList(w.ed.Project().EntityData())
				if !pending {
					pending = true
					refreshBindings()
				}
			}
		})
	}
	w.ed.Project().OnEntityDataUpdated.Add(refresh)
	refresh(nil)
}

func (dui *WorkspaceDetailsUI) open() {
	defer tracing.NewRegion("WorkspaceDetailsUI.open").End()
	dui.detailsArea.UI.Show()
	dui.entityDataSelectorOverlay.UI.Hide()
	dui.entityDataListTemplate.UI.Hide()
	dui.boundEntityDataTemplate.UI.Hide()
	dui.shaderInstanceDataTemplate.UI.Hide()
	dui.reload()
}

func (dui *WorkspaceDetailsUI) selection() []*editor_stage_manager.StageEntity {
	if dui.pinned != nil {
		return []*editor_stage_manager.StageEntity{dui.pinned}
	}
	return dui.workspace.Value().stageView.Manager().Selection()
}

func (dui *WorkspaceDetailsUI) unpin() {
	dui.pinned = nil
	dui.doc.SetElementClasses(dui.pinButton, "icon")
	dui.reload()
}

func (dui *WorkspaceDetailsUI) entitySelected(*editor_stage_manager.StageEntity) {
	if dui.pinned == nil {
		dui.reload()
		dui.detailsBody.UIPanel.ResetScroll()
	}
}

func (dui *WorkspaceDetailsUI) entityDeselected(*editor_stage_manager.StageEntity) {
	if dui.pinned == nil {
		dui.reload()
	}
}

func (dui *WorkspaceDetailsUI) submitDetailsName(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.submitDetailsName").End()
	newName := e.UI.ToInput().Text()
	w := dui.workspace.Value()
	h := &detailSetNameHistory{
		w:        dui,
		nextName: newName,
	}
	for _, e := range dui.selection() {
		h.entities = append(h.entities, e)
		h.prevName = append(h.prevName, e.Name())
		e.SetName(newName)
		w.hierarchyUI.updateEntityName(e.StageData.Description.Id, newName)
	}
	w.ed.History().Add(h)
}

func (dui *WorkspaceDetailsUI) applyTransform(kind transformKind, axis int, v float32) {
	man := dui.workspace.Value().stageView.Manager()
	sel := dui.selection()
	if len(sel) > 1 {
		sel = man.HierarchyRespectiveSelection()
	}
	typ := transformHistoryTypePosition
	switch kind {
	case transformPos:
		typ = transformHistoryTypePosition
	case transformRot:
		typ = transformHistoryTypeRotation
	case transformScale:
		typ = transformHistoryTypeScale
	}
	tformHistory := &detailTransformHistory{
		manager:       man,
		transformType: typ,
		entities:      slices.Clone(sel),
	}
	for _, s := range sel {
		var cur matrix.Vec3
		switch kind {
		case transformPos:
			cur = s.Transform.Position()
		case transformRot:
			cur = s.Transform.Rotation()
		case transformScale:
			cur = s.Transform.Scale()
		}
		tformHistory.prevValues = append(tformHistory.prevValues, cur)
		switch axis {
		case 0:
			cur.SetX(matrix.Float(v))
		case 1:
			cur.SetY(matrix.Float(v))
		case 2:
			cur.SetZ(matrix.Float(v))
		}
		switch kind {
		case transformPos:
			s.Transform.SetPosition(cur)
		case transformRot:
			s.Transform.SetRotation(cur)
		case transformScale:
			s.Transform.SetScale(cur)
		}
		tformHistory.nextValues = append(tformHistory.nextValues, cur)
		man.RefitBVH(s)
		for _, db := range s.DataBindings() {
			data_binding_renderer.Updated(db, weak.Make(dui.workspace.Value().Host), s)
		}
	}
	man.OnTransformsChanged.Execute()
	history := dui.workspace.Value().ed.History()
	if last, ok := history.Last(); ok {
		if t, ok := last.(*detailTransformHistory); ok && t.transformType == typ && slices.Equal(t.entities, sel) {
			tformHistory.prevValues = t.prevValues
			history.AddOrReplaceLast(tformHistory)
			return
		}
	}
	history.Add(tformHistory)
}

func (dui *WorkspaceDetailsUI) setPosX(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setPosX").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformPos, 0, float32(v))
}

func (dui *WorkspaceDetailsUI) setPosY(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setPosY").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformPos, 1, float32(v))
}

func (dui *WorkspaceDetailsUI) setPosZ(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setPosZ").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformPos, 2, float32(v))
}

func (dui *WorkspaceDetailsUI) setRotX(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setRotX").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformRot, 0, float32(v))
}

func (dui *WorkspaceDetailsUI) setRotY(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setRotY").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformRot, 1, float32(v))
}

func (dui *WorkspaceDetailsUI) setRotZ(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setRotZ").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformRot, 2, float32(v))
}

func (dui *WorkspaceDetailsUI) setScaleX(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setScaleX").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformScale, 0, float32(v))
}

func (dui *WorkspaceDetailsUI) setScaleY(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setScaleY").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformScale, 1, float32(v))
}

func (dui *WorkspaceDetailsUI) setScaleZ(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.setScaleZ").End()
	v := toFloat(e.UI.ToInput().Text())
	dui.applyTransform(transformScale, 2, float32(v))
}

func (dui *WorkspaceDetailsUI) showEntityDataSelector(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.showEntityDataSelector").End()
	if len(dui.selection()) == 0 {
		return
	}
	dui.entityDataSelectorOverlay.UI.Show()
	// CSS z-index only orders the Details document. The viewport gizmo
	// paints independently, beneath the UI manager's modal layer.
	w := dui.workspace.Value()
	w.UiMan.SetModalLayer(dui.entityDataSelectorOverlay.UI, nil)
	dui.entityDataList.UI.Show()
	dui.entityDataListTemplate.UI.Hide()
	dui.entityDataSearch.UI.ToInput().SetTextWithoutEvent("")
	dui.filterEntityDataList("")
	// The button takes focus after its click handler returns.
	w.Host.RunNextFrame(func() {
		if elementIsActive(dui.entityDataSelectorOverlay) {
			dui.entityDataSearch.UI.ToInput().Focus()
		}
	})
}

func (dui *WorkspaceDetailsUI) closeEntityDataSelector(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.closeEntityDataSelector").End()
	if !elementIsActive(dui.entityDataSelectorOverlay) {
		return
	}
	dui.entityDataSearch.UI.ToInput().RemoveFocus()
	dui.entityDataSelectorOverlay.UI.Hide()
	dui.workspace.Value().UiMan.SetModalLayer(nil, nil)
}

func (dui *WorkspaceDetailsUI) searchEntityData(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.searchEntityData").End()
	dui.filterEntityDataList(e.UI.ToInput().Text())
}

func (dui *WorkspaceDetailsUI) filterEntityDataList(query string) {
	q := strings.ToLower(query)
	for _, c := range dui.entityDataList.Children[1:] {
		name := strings.ToLower(c.InnerLabel().Text())
		if q == "" || strings.Contains(name, q) || strings.Contains(strings.ToLower(c.Attribute("data-component-id")), q) {
			c.UI.Show()
		} else {
			c.UI.Hide()
		}
	}
	dui.entityDataList.UI.SetDirty(ui.DirtyTypeLayout)
}

func (dui *WorkspaceDetailsUI) addEntityData(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.addEntityData").End()
	dui.addEntityDataBykey(e.Attribute("data-component-id"))
}

func (dui *WorkspaceDetailsUI) addEntityDataBykey(key string) (*entity_data_binding.EntityDataEntry, bool) {
	defer tracing.NewRegion("WorkspaceDetailsUI.addEntityDataBykey").End()
	w := dui.workspace.Value()
	g, ok := w.ed.Project().EntityDataBinding(key)
	if !ok {
		slog.Error("failed to locate the entity binding data", "key", key)
		return nil, false
	}
	sel := dui.selection()
	if len(sel) != 1 {
		return nil, false
	}
	target := sel[0]
	de := w.attachEntityData(target, g)
	dui.createDataBindingEntry(de, dui.boundEntityDataTemplate)
	data_binding_renderer.ShowSpecific(de, weak.Make(w.Host), target)
	dui.closeEntityDataSelector(nil)
	w.ed.History().Add(&EntityDataAttachHistory{
		DetailsWorkspace: dui,
		Entity:           target,
		Data:             de,
	})
	return de, true
}

func (dui *WorkspaceDetailsUI) createDataBindingEntry(g *entity_data_binding.EntityDataEntry, tpl *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.createDataBindingEntry").End()
	bindIdx := len(tpl.Parent.Value().Children) - 1
	cpy := dui.doc.DuplicateElementWithoutApplyStyles(tpl)
	header, rows := cpy.Children[0], cpy.Children[1]
	title := g.Name
	if g.BoundData != nil {
		title = componentTitle(g.Name, g.Gen)
		header.SetAttribute("title", g.Gen.RegisterKey)
	}
	if g.BoundData != nil && len(g.UnresolvedFields) > 0 {
		title += " (unresolved fields)"
	}
	header.Children[0].Children[1].InnerLabel().SetText(title)
	if len(header.Children) > 1 {
		for _, control := range header.Children[1].Children {
			control.SetAttribute("data-bindidx", strconv.Itoa(bindIdx))
			dui.workspace.Value().tooltips.BindRow(control)
			if (g.BoundData == nil && !control.HasClass("deleteButton")) ||
				(control.HasClass("audioButton") && !isAudioBinding(g)) ||
				(control.HasClass("motionButton") && (g.Gen.RegisterKey != motionComponent.BindingKey() || g.FieldValueByName("Id") == content_id.Motion(""))) {
				control.UI.Hide()
			}
		}
	}
	fieldDiv := rows.Children[0]
	fields := []*document.Element{fieldDiv}
	if len(g.Fields) == 0 {
		fieldDiv.UI.Hide()
	} else if len(g.Fields) > 1 {
		fields = append(fields, dui.doc.DuplicateElementRepeatWithoutApplyStyles(fieldDiv, len(g.Fields)-1)...)
	}
	if g.BoundData == nil {
		dui.doc.ApplySubtreeStyles(cpy)
		return
	}
	dui.effectParameterRows(g, fieldDiv, bindIdx)
	dui.motionParameterRows(g, fieldDiv, bindIdx)
	for i := range g.Fields {
		for _, c := range fields[i].Children {
			c.UI.Hide()
		}
		fields[i].SetAttribute("data-fieldidx", strconv.Itoa(i))
		fields[i].SetAttribute("data-bindidx", strconv.Itoa(bindIdx))
		field := g.Fields[i].Schema
		if field.Hidden || motionFieldHidden(g, field.Name) {
			fields[i].UI.Hide()
			continue
		}
		dui.bindProperty(fields[i], componentHelp(g, field))
		optionsSelect := field.Options
		switch field.OptionsSource {
		case "animations":
			optionsSelect = dui.selectAnimationNames(g)
		case "sprites":
			optionsSelect = dui.selectSpriteKeys(g)
		case "spriteClips":
			optionsSelect = dui.selectSpriteClipNames(g)
		}
		nameSpan := fields[i].Children[0]
		nameSpan.UI.Show()
		textInput := fields[i].Children[1]
		checkInput := fields[i].Children[2]
		// propertyInputs emits Vec2, Vec3 and Vec4 controls in that order.
		vectors := fields[i].Children[3:6]
		colorInput := fields[i].Children[6]
		selectInput := fields[i].Children[7]
		var contentIdInput *document.Element
		if len(fields[i].Children) > 8 {
			contentIdInput = fields[i].Children[8]
		}
		var entityIdInput *document.Element
		if len(fields[i].Children) > 9 {
			entityIdInput = fields[i].Children[9]
		}
		nameSpan.InnerLabel().SetText(propertyWordBoundary.ReplaceAllString(g.Fields[i].Name, "$1 $2"))
		slot := g.Fields[i].Idx
		v := reflect.ValueOf(g.BoundData).Elem().Field(slot)
		var valReload func()
		if len(optionsSelect) > 0 || len(field.Enum) > 0 {
			selectInput.UI.Show()
			sel := selectInput.Children[0].UI.ToSelect()
			editor_theme.StyleSelect(sel)
			valReload = func() {
				sel.ClearOptions()
				opts := []ui.SelectOption{}
				if len(optionsSelect) > 0 {
					for i := range optionsSelect {
						opts = append(opts, ui.SelectOption{Name: optionsSelect[i], Value: optionsSelect[i]})
					}
				} else {
					for k, raw := range field.Enum {
						value := string(raw)
						if len(raw) > 0 && raw[0] == '"' {
							if err := json.Unmarshal(raw, &value); err != nil {
								continue
							}
						}
						opts = append(opts, ui.SelectOption{Name: enumOptionName(field.Name, k), Value: value})
					}
				}
				slices.SortStableFunc(opts, func(a, b ui.SelectOption) int {
					return klib.StringValueCompare(a.Value, b.Value)
				})
				for _, opt := range opts {
					sel.AddOption(opt.Name, opt.Value)
				}
				sel.PickOptionByLabelWithoutEvent(fmt.Sprint(v.Interface()))
			}
		} else if g.Fields[i].IsContentId() {
			contentIdInput.UI.Show()
			child := contentIdInput.Children[0]
			child.SetAttribute("data-type", field.ContentType)
			valReload = func() {
				id := g.FieldString(slot)
				child.SetAttribute("data-contentid", id)
				str := id
				if str == "" {
					str = fmt.Sprintf("empty (%s)", field.ContentType)
				} else {
					cc, err := dui.workspace.Value().ed.Cache().Read(str)
					if err == nil {
						str = cc.Config.Name
					}
				}
				child.InnerLabel().SetText(str)
			}
		} else if g.Fields[i].IsEntityId() && entityIdInput != nil {
			entityIdInput.UI.Show()
			child := entityIdInput.Children[0]
			valReload = func() {
				dui.setEntityIdInputValue(child, engine.EntityId(g.FieldString(slot)))
			}
		} else if g.Fields[i].IsInput() {
			textInput.UI.Show()
			valReload = func() {
				u := textInput.Children[0].UI.ToInput()
				u.SetPlaceholder(g.Fields[i].Name + "...")
				if g.Fields[i].IsNumber() {
					u.SetTextWithoutEvent(g.FieldNumberAsString(i))
				} else {
					u.SetTextWithoutEvent(g.FieldString(slot))
				}
			}
		} else if g.Fields[i].IsCheckbox() {
			checkInput.UI.Show()
			valReload = func() {
				checkInput.Children[0].UI.ToCheckbox().SetCheckedWithoutEvent(g.FieldBool(slot))
			}
		} else if g.Fields[i].IsVec2() || g.Fields[i].IsVec3() || g.Fields[i].IsVec4() {
			vector := vectors[v.Len()-2]
			vector.UI.Show()
			for j, input := range vector.Children {
				input.SetAttribute("data-inneridx", strconv.Itoa(j))
			}
			valReload = func() {
				for j, input := range vector.Children {
					input.UI.ToInput().SetTextWithoutEvent(g.FieldVectorComponentAsString(slot, j))
				}
			}
		} else if g.Fields[i].IsColor() {
			colorInput.UI.Show()
			valReload = func() {
				color := matrix.Color{}
				for j := range 4 {
					color[j] = g.FieldVectorComponent(slot, j)
				}
				setColorField(colorInput.Children[0], color)
			}
		}
		if valReload != nil {
			dui.TargetedElementValueReload[v] = valReload
			valReload()
		}
	}
	dui.doc.ApplySubtreeStyles(cpy)
	dui.doc.SetupInputTabIndexs()
}

func (dui *WorkspaceDetailsUI) changeShaderData(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.changeShaderData").End()
	dui.commonChangeData(e, true)
}

func (dui *WorkspaceDetailsUI) changeData(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.changeData").End()
	dui.commonChangeData(e, false)
}

func setColorField(e *document.Element, color matrix.Color) {
	e.UIPanel.SetColor(color)
	e.Parent.Value().Children[1].InnerLabel().SetText(strings.ToUpper(color.Hex()))
}

func (dui *WorkspaceDetailsUI) showColorPicker(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.showColorPicker").End()
	w := dui.workspace.Value()
	w.ed.BlurInterface()
	color_picker.Show(w.Host, color_picker.Config{
		Color: e.UI.ToPanel().Color(),
		OnAccept: func(color matrix.Color) {
			w.ed.FocusInterface()
			setColorField(e, color)
			dui.commonChangeData(e, e.Attribute("data-shader") == "true")
		},
		OnCancel: w.ed.FocusInterface,
	})
}

func (dui *WorkspaceDetailsUI) clickSelectContentId(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.selectContentId").End()
	w := dui.workspace.Value()
	w.ed.BlurInterface()
	content_selector.Show(w.ed, e.Attribute("data-type"),
		func(id string) {
			w.ed.FocusInterface()
			e.SetAttribute("data-contentid", id)
			e.InnerLabel().SetText(id)
			dui.commonChangeData(e, false)
		}, w.ed.FocusInterface)
}

func (dui *WorkspaceDetailsUI) clickSelectMesh(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.clickSelectMesh").End()
	w := dui.workspace.Value()
	w.ed.BlurInterface()
	content_selector.Show(w.ed, (content_database.Mesh{}).TypeName(), func(id string) {
		w.ed.FocusInterface()
		dui.changeMesh(id)
	}, w.ed.FocusInterface)
}

func (dui *WorkspaceDetailsUI) openMesh(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.openMesh").End()
	if e.Attribute("data-type") != (content_database.Mesh{}).TypeName() {
		return
	}
	id := e.Attribute("data-contentid")
	if id == "" {
		return
	}
	ref := kaiju_mesh.ParseMeshRef(id)
	w := dui.workspace.Value()
	if _, err := w.ed.Cache().Read(ref.Asset); err != nil {
		return
	}
	if err := w.ed.SelectWorkspace("content"); err != nil {
		return
	}
	w.ed.Events().OnFocusContent.Execute(id)
}

func (dui *WorkspaceDetailsUI) openContent(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.openContent").End()
	switch e.Attribute("data-type") {
	case (content_database.Material{}).TypeName():
		dui.openMaterial(e)
	case (content_database.Mesh{}).TypeName():
		dui.openMesh(e)
	case (content_database.Motion{}).TypeName():
		dui.openMotionAsset(e.Attribute("data-contentid"))
	}
}

func (dui *WorkspaceDetailsUI) clickSelectMaterial(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.clickSelectMaterial").End()
	w := dui.workspace.Value()
	w.ed.BlurInterface()
	content_selector.Show(w.ed, (content_database.Material{}).TypeName(), func(id string) {
		w.ed.FocusInterface()
		dui.changeMaterial(id)
	}, w.ed.FocusInterface)
}

func (dui *WorkspaceDetailsUI) openMaterial(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.openMaterial").End()
	if e.Attribute("data-type") != (content_database.Material{}).TypeName() {
		return
	}
	id := e.Attribute("data-contentid")
	if id == "" {
		return
	}
	studio, ok := dui.workspace.Value().ed.Workspace("material")
	if !ok {
		return
	}
	if opener, ok := studio.(interface{ OpenMaterial(string) bool }); ok {
		opener.OpenMaterial(id)
	}
}

func (dui *WorkspaceDetailsUI) clickSelectEntityId(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.selectEntityId").End()
	w := dui.workspace.Value()
	w.ed.BlurInterface()
	options := []context_menu.ContextMenuOption{{
		Label: "None",
		Call: func() {
			dui.setEntityIdInputValue(e, "")
			dui.commonChangeData(e, false)
		},
	}}
	for _, entity := range w.stageView.Manager().Entities() {
		if entity == nil || entity.IsDeleted() {
			continue
		}
		id := engine.EntityId(entity.StageData.Description.Id)
		label := fmt.Sprintf("%s%s", strings.Repeat("  ", entity.Depth()), entityIdDisplayName(entity.Name(), id))
		options = append(options, context_menu.ContextMenuOption{
			Label: label,
			Call: func() {
				dui.setEntityIdInputValue(e, id)
				dui.commonChangeData(e, false)
			},
		})
	}
	context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.ed.FocusInterface)
}

func (dui *WorkspaceDetailsUI) selectLinkedEntity(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.selectLinkedEntity").End()
	man := dui.workspace.Value().stageView.Manager()
	target, ok := man.EntityById(e.Attribute("data-entityid"))
	if !ok || target.IsDeleted() || target.IsLocked() {
		return
	}
	man.SelectEntities([]*editor_stage_manager.StageEntity{target}, editor_stage_manager.SelectionModeReplace)
}

func (dui *WorkspaceDetailsUI) clearEntityId(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.clearEntityId").End()
	target := entityIdInputElement(e)
	if target == nil {
		return
	}
	dui.setEntityIdInputValue(target, "")
	dui.commonChangeData(target, false)
}

// Keep the shared field style and binding role when drag or validation state changes.
func (dui *WorkspaceDetailsUI) setReferenceState(e *document.Element, state ...string) {
	role := "dataContentId"
	if e.HasClass("dataEntityId") {
		role = "dataEntityId"
	}
	dui.doc.SetElementClasses(e, append([]string{"edInput", role}, state...)...)
}

func (dui *WorkspaceDetailsUI) entityIdDrop(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.entityIdDrop").End()
	dui.setReferenceState(e)
	id, ok := dui.firstDraggedEntityId()
	if !ok {
		return
	}
	dui.setEntityIdInputValue(e, id)
	dui.commonChangeData(e, false)
}

func (dui *WorkspaceDetailsUI) entityIdDragEnter(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.entityIdDragEnter").End()
	if _, ok := dui.firstDraggedEntityId(); !ok {
		return
	}
	dui.setReferenceState(e, "dragHover")
}

func (dui *WorkspaceDetailsUI) entityIdDragExit(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.entityIdDragExit").End()
	w := dui.workspace.Value()
	if id := engine.EntityId(e.Attribute("data-entityid")); id != "" {
		if entity, ok := w.stageView.Manager().EntityById(string(id)); !ok || entity.IsDeleted() {
			dui.setReferenceState(e, "dataEntityIdInvalid")
			return
		}
	}
	dui.setReferenceState(e)
}

func (dui *WorkspaceDetailsUI) firstDraggedEntityId() (engine.EntityId, bool) {
	dd, ok := windowing.DragData().(HierarchyEntityDragData)
	if !ok {
		return "", false
	}
	man := dui.workspace.Value().stageView.Manager()
	for _, id := range dd.ids {
		entity, ok := man.EntityById(id)
		if ok && !entity.IsDeleted() {
			return engine.EntityId(id), true
		}
	}
	return "", false
}

func (dui *WorkspaceDetailsUI) setEntityIdInputValue(e *document.Element, id engine.EntityId) {
	e.SetAttribute("data-entityid", string(id))
	label, valid := dui.entityIdLabel(id)
	e.InnerLabel().SetText(label)
	if valid {
		dui.setReferenceState(e)
	} else {
		dui.setReferenceState(e, "dataEntityIdInvalid")
	}
}

func (dui *WorkspaceDetailsUI) setMeshInputValue(meshId string) {
	dui.detailsMesh.SetAttribute("data-contentid", meshId)
	if meshId == "" {
		dui.detailsMesh.InnerLabel().SetText("empty (Mesh)")
		return
	}
	str := meshId
	ref := kaiju_mesh.ParseMeshRef(meshId)
	cc, err := dui.workspace.Value().ed.Cache().Read(ref.Asset)
	if err == nil {
		str = cc.Config.Name
		if ref.Key != "" {
			if submesh, ok := meshConfigSubmesh(cc.Config.Mesh, ref.Key); ok {
				str = fmt.Sprintf("%s / %s", cc.Config.Name, meshStageName(submesh.Name, submesh.Key))
			} else {
				str = fmt.Sprintf("%s / %s", cc.Config.Name, ref.Key)
			}
		}
	} else if name, ok := primitiveMeshName(meshId); ok {
		str = name
	}
	dui.detailsMesh.InnerLabel().SetText(str)
}

func primitiveMeshName(meshId string) (string, bool) {
	switch rendering.PrimitiveMesh(meshId) {
	case rendering.PrimitiveMeshTexturableCube:
		return "Cube", true
	case rendering.PrimitiveMeshSphere:
		return "Sphere", true
	case rendering.PrimitiveMeshPlane:
		return "Plane", true
	case rendering.PrimitiveMeshCapsule:
		return "Capsule", true
	case rendering.PrimitiveMeshCylinder:
		return "Cylinder", true
	case rendering.PrimitiveMeshCone:
		return "Cone", true
	case rendering.PrimitiveMeshArrow:
		return "Arrow", true
	default:
		return "", false
	}
}

func meshDragAccepted(cc content_database.CachedContent, key string) bool {
	if cc.Config.Type != (content_database.Mesh{}).TypeName() {
		return true
	}
	return key != "" || len(meshSubmeshes(cc.Config.Mesh)) == 0
}

func (dui *WorkspaceDetailsUI) setMaterialInputValue(materialId string) {
	dui.detailsMaterial.SetAttribute("data-contentid", materialId)
	if materialId == "" {
		dui.detailsMaterial.InnerLabel().SetText("empty (Material)")
		return
	}
	str := materialId
	cc, err := dui.workspace.Value().ed.Cache().Read(str)
	if err == nil {
		str = cc.Config.Name
	}
	dui.detailsMaterial.InnerLabel().SetText(str)
}

func (dui *WorkspaceDetailsUI) entityIdLabel(id engine.EntityId) (string, bool) {
	if id == "" {
		return "empty (Entity)", true
	}
	entity, ok := dui.workspace.Value().stageView.Manager().EntityById(string(id))
	if !ok || entity.IsDeleted() {
		return fmt.Sprintf("missing (%s)", id), false
	}
	return entityIdDisplayName(entity.Name(), id), true
}

func entityIdDisplayName(name string, id engine.EntityId) string {
	return fmt.Sprintf("%s (%s)", name, id)
}

func entityIdInputElement(e *document.Element) *document.Element {
	if e == nil {
		return nil
	}
	if e.HasClass("dataEntityId") {
		return e
	}
	parent := e.Parent.Value()
	if parent == nil {
		return nil
	}
	for _, child := range parent.Children {
		if child.HasClass("dataEntityId") {
			return child
		}
	}
	return nil
}

func (dui *WorkspaceDetailsUI) contentIdDrop(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.contentIdDrop").End()
	w := dui.workspace.Value()
	dui.setReferenceState(e)
	dd, ok := windowing.DragData().(StageDragContent)
	if !ok {
		return
	}
	cc, err := w.ed.Cache().Read(dd.id)
	if err != nil {
		return
	}
	if cc.ImportError() != nil || !cc.MatchesType(e.Attribute("data-type")) {
		return
	}
	value := cc.Id()
	if cc.Config.Type == (content_database.Mesh{}).TypeName() {
		if !meshDragAccepted(cc, dd.key) {
			return
		}
		value = dd.MeshRef()
	}
	e.SetAttribute("data-contentid", value)
	e.InnerLabel().SetText(value)
	dui.commonChangeData(e, false)
}

func (dui *WorkspaceDetailsUI) contentIdDragEnter(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.contentIdDragEnter").End()
	dd, ok := windowing.DragData().(StageDragContent)
	if !ok {
		return
	}
	w := dui.workspace.Value()
	cc, err := w.ed.Cache().Read(dd.id)
	if err != nil {
		return
	}
	if cc.ImportError() != nil || !cc.MatchesType(e.Attribute("data-type")) {
		return
	}
	if cc.Config.Type == (content_database.Mesh{}).TypeName() && !meshDragAccepted(cc, dd.key) {
		return
	}
	dui.setReferenceState(e, "dragHover")
}

func (dui *WorkspaceDetailsUI) contentIdDragExit(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.contentIdDragExit").End()
	dui.setReferenceState(e)
}

func (dui *WorkspaceDetailsUI) meshIdDrop(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.meshIdDrop").End()
	w := dui.workspace.Value()
	dui.setReferenceState(e)
	dd, ok := windowing.DragData().(StageDragContent)
	if !ok {
		return
	}
	cc, err := w.ed.Cache().Read(dd.id)
	if err != nil {
		return
	}
	if cc.Config.Type != (content_database.Mesh{}).TypeName() {
		return
	}
	if !meshDragAccepted(cc, dd.key) {
		return
	}
	dui.changeMesh(dd.MeshRef())
}

func (dui *WorkspaceDetailsUI) meshIdDragEnter(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.meshIdDragEnter").End()
	dd, ok := windowing.DragData().(StageDragContent)
	if !ok {
		return
	}
	w := dui.workspace.Value()
	cc, err := w.ed.Cache().Read(dd.id)
	if err != nil {
		return
	}
	if cc.Config.Type != (content_database.Mesh{}).TypeName() {
		return
	}
	if !meshDragAccepted(cc, dd.key) {
		return
	}
	dui.setReferenceState(e, "dragHover")
}

func (dui *WorkspaceDetailsUI) meshIdDragExit(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.meshIdDragExit").End()
	dui.setReferenceState(e)
}

func (dui *WorkspaceDetailsUI) materialIdDrop(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.materialIdDrop").End()
	w := dui.workspace.Value()
	dui.setReferenceState(e)
	dd, ok := windowing.DragData().(StageDragContent)
	if !ok {
		return
	}
	cc, err := w.ed.Cache().Read(dd.id)
	if err != nil {
		return
	}
	if cc.Config.Type != (content_database.Material{}).TypeName() {
		return
	}
	dui.changeMaterial(cc.Id())
}

func (dui *WorkspaceDetailsUI) materialIdDragEnter(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.materialIdDragEnter").End()
	dd, ok := windowing.DragData().(StageDragContent)
	if !ok {
		return
	}
	w := dui.workspace.Value()
	cc, err := w.ed.Cache().Read(dd.id)
	if err != nil {
		return
	}
	if cc.Config.Type != (content_database.Material{}).TypeName() {
		return
	}
	dui.setReferenceState(e, "dragHover")
}

func (dui *WorkspaceDetailsUI) materialIdDragExit(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.materialIdDragExit").End()
	dui.setReferenceState(e)
}

func (dui *WorkspaceDetailsUI) changeMesh(meshId string) {
	defer tracing.NewRegion("WorkspaceDetailsUI.changeMesh").End()
	w := dui.workspace.Value()
	sel := dui.selection()
	if len(sel) == 0 {
		return
	}
	entity := sel[0]
	if entity.StageData.Description.Mesh == meshId {
		return
	}
	h := &detailsMeshChangeHistory{
		workspace:  w,
		detailsUI:  dui,
		entity:     entity,
		fromMeshId: entity.StageData.Description.Mesh,
		toMeshId:   meshId,
		fromMatId:  entity.StageData.Description.Material,
		fromTexIds: cloneTextureIDs(entity.StageData.Description.Textures),
		fromShader: stages.DescribeShaderData(entity.StageData.ShaderData),
	}
	if h.apply(meshId) {
		h.toMatId = entity.StageData.Description.Material
		h.toTexIds = cloneTextureIDs(entity.StageData.Description.Textures)
		h.toShader = stages.DescribeShaderData(entity.StageData.ShaderData)
		h.toStateSet = true
		w.ed.History().Add(h)
	}
}

func (dui *WorkspaceDetailsUI) changeMaterial(materialId string) {
	defer tracing.NewRegion("WorkspaceDetailsUI.changeMaterial").End()
	w := dui.workspace.Value()
	sel := dui.selection()
	if len(sel) == 0 {
		return
	}
	entity := sel[0]
	if entity.StageData.Description.Material == materialId {
		return
	}
	h := &detailsMaterialChangeHistory{
		workspace:      w,
		detailsUI:      dui,
		entity:         entity,
		fromMaterialId: entity.StageData.Description.Material,
		toMaterialId:   materialId,
		fromTextureIds: cloneTextureIDs(entity.StageData.Description.Textures),
		fromShader:     stages.DescribeShaderData(entity.StageData.ShaderData),
	}
	if h.apply(materialId, nil) {
		h.toTextureIds = cloneTextureIDs(entity.StageData.Description.Textures)
		w.ed.History().Add(h)
	}
}

func (dui *WorkspaceDetailsUI) reloadTargetedValues() {
	for _, reload := range dui.TargetedElementValueReload {
		reload()
	}
}

func (dui *WorkspaceDetailsUI) commonChangeData(e *document.Element, isShaderData bool) bool {
	root := e.Parent.Value().Parent.Value()
	if !isShaderData && root.Attribute("data-parameter") != "" {
		return dui.changeParameter(root, e)
	}
	w := dui.workspace.Value()
	sel := dui.selection()
	if len(sel) == 0 {
		return false
	}
	entity := sel[0]
	if isShaderData {
		if _, dynamic := entity.StageData.ShaderData.(*rendering.PropertyDrawInstance); dynamic {
			return dui.changeProperty(entity, e)
		}
	}
	idx, err := strconv.Atoi(root.Attribute("data-fieldidx"))
	if err != nil {
		return false
	}
	h := &detailsDataChangeHistory{}
	success := false
	if isShaderData {
		v := reflect.ValueOf(entity.StageData.ShaderData).Elem().Field(idx)
		h.ValueChangeProcedure = func(newVal reflect.Value) {
			v.Set(newVal)
			if reload, ok := dui.TargetedElementValueReload[v]; ok {
				reload()
			} else {
				dui.reload()
			}
		}
		h.From = v.Interface()
		if success = reflectAssignChanges(e, v); success {
			h.To = v.Interface()
		}
	} else {
		pIdx, err := strconv.Atoi(root.Attribute("data-bindidx"))
		if err == nil && pIdx >= 0 && pIdx < len(entity.DataBindings()) {
			target := entity.DataBindings()[pIdx]
			if idx < 0 || idx >= len(target.Fields) {
				return false
			}
			field := target.Fields[idx]
			rebuild := motionLayoutField(target, field.Name)
			version := target.Version
			v := reflect.ValueOf(target.BoundData).Elem().Field(field.Idx)
			h.ValueChangeProcedure = func(newVal reflect.Value) {
				v, err := restoreComponentValue(target, version, field.Name, newVal.Interface())
				if err != nil {
					slog.Warn("could not restore component field", "field", field.Name, "error", err)
					return
				}
				data_binding_renderer.Updated(target, weak.Make(w.Host), entity)
				if reload, ok := dui.TargetedElementValueReload[v]; ok && !rebuild {
					reload()
				} else {
					dui.reload()
				}
			}
			h.From = v.Interface()
			if ok := reflectAssignChanges(e, v); ok {
				data_binding_renderer.Updated(target, weak.Make(w.Host), entity)
				success = true
				h.To = v.Interface()
				if rebuild && h.From != h.To {
					dui.reload()
				}
			}
		}
	}
	if success {
		if !reflect.DeepEqual(h.From, h.To) {
			w.ed.History().Add(h)
		}
	}
	return success
}

func reflectAssignChanges(e *document.Element, v reflect.Value) bool {
	ii := e.Attribute("data-inneridx")
	if ii != "" {
		if iidx, err := strconv.Atoi(ii); err != nil {
			return false
		} else {
			v = v.Index(iidx)
		}
	}
	inputText := ""
	switch e.UI.Type() {
	case ui.ElementTypeInput:
		inputText = e.UI.ToInput().Text()
	case ui.ElementTypeSelect:
		inputText = e.UI.ToSelect().Value()
	case ui.ElementTypePanel:
		if e.HasClass("dataContentId") {
			inputText = e.InnerLabel().Text()
		} else if e.HasClass("dataEntityId") {
			inputText = e.Attribute("data-entityid")
		}
	}
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(toInt(inputText))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		v.SetUint(toUint(inputText))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(toFloat(inputText))
	case reflect.String:
		v.SetString(inputText)
	case reflect.Bool:
		v.SetBool(e.UI.ToCheckbox().IsChecked())
	case reflect.Array, reflect.Slice:
		if e.HasClass("edColorPickInput") {
			color := e.UI.ToPanel().Color()
			for j := 0; j < len(color) && j < v.Len(); j++ {
				v.Index(j).SetFloat(float64(color[j]))
			}
		}
	}
	return true
}

func enumOptionName(fieldName, enumName string) string {
	if !strings.HasPrefix(enumName, fieldName) {
		return enumName
	}
	trimmed := strings.TrimPrefix(enumName, fieldName)
	if trimmed == "" {
		return enumName
	}
	r, _ := utf8.DecodeRuneInString(trimmed)
	if !unicode.IsUpper(r) {
		return enumName
	}
	return trimmed
}

func (dui *WorkspaceDetailsUI) reload() {
	defer tracing.NewRegion("WorkspaceDetailsUI.reload").End()
	dui.motionPreview.close()
	dui.workspace.Value().tooltips.Hide()
	dui.workspace.Value().StopAudioPreview()
	sel := dui.selection()
	dui.detailsEmpty.UI.SetVisibility(len(sel) == 0)
	dui.detailsBody.UI.SetVisibility(len(sel) > 0)
	dui.updateExtensionVisibility()
	dui.pinButton.UI.SetVisibility(len(sel) == 1)
	dui.renderingGroup.UI.SetVisibility(len(sel) == 1)
	dui.propertyDraw, dui.propertyEdit, dui.propertyInput = nil, nil, nil
	// Hidden rows must not keep callbacks pointing at a previous layout.
	clear(dui.TargetedElementValueReload)
	if len(sel) == 0 {
		dui.closeEntityDataSelector(nil)
		return
	}
	if len(sel) > 1 {
		dui.detailsName.UI.ToInput().SetTextWithoutEvent("")
		dui.detailsMultiSelect.UI.Show()
		dui.shaderInstanceData.UI.Hide()
		dui.detailsEntityDataTable.UI.Hide()
		return
	} else {
		dui.detailsMultiSelect.UI.Hide()
		dui.shaderInstanceData.UI.Show()
		dui.detailsEntityDataTable.UI.Show()
	}
	e := sel[len(sel)-1]
	dui.propertyDraw, _ = e.StageData.ShaderData.(*rendering.PropertyDrawInstance)
	if dui.propertyDraw != nil {
		dui.propertyRevision = dui.propertyDraw.PropertyRevision()
	}
	dui.detailsName.UI.ToInput().SetTextWithoutEvent(e.Name())
	dui.setMeshInputValue(e.StageData.Description.Mesh)
	dui.setMaterialInputValue(e.StageData.Description.Material)
	dui.previousPosition = matrix.Vec3Inf(1)
	dui.previousRotation = matrix.Vec3Inf(1)
	dui.previousScale = matrix.Vec3Inf(1)
	dui.update()
	// > 0, don't delete template
	for i := len(dui.boundEntityDataList.Children) - 1; i > 0; i-- {
		dui.doc.RemoveElementWithoutApplyStyles(dui.boundEntityDataList.Children[i])
	}
	// > 0, don't delete template
	for i := len(dui.shaderInstanceDataList.Children) - 1; i > 0; i-- {
		dui.doc.RemoveElementWithoutApplyStyles(dui.shaderInstanceDataList.Children[i])
	}
	if dui.propertyDraw != nil {
		dui.createPropertyEntry(dui.propertyDraw)
	} else if e.StageData.ShaderData != nil {
		g := entity_data_binding.ToDataBinding("Shader data", e.StageData.ShaderData)
		dui.createDataBindingEntry(&g, dui.shaderInstanceDataTemplate)
	}
	// TODO:  Multi-select stuff
	db := e.DataBindings()
	for _, a := range db {
		dui.createDataBindingEntry(a, dui.boundEntityDataTemplate)
	}
}

func (dui *WorkspaceDetailsUI) pasteEntityDataAsNew(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.pasteEntityDataAsNew").End()
	paste := dui.copiedEntityData.Value()
	if paste == nil {
		slog.Warn("nothing copied to paste")
		return
	}
	w := dui.workspace.Value()
	w.ed.History().BeginTransaction()
	var de *entity_data_binding.EntityDataEntry
	var ok bool
	if de, ok = dui.addEntityDataBykey(paste.Gen.RegisterKey); ok {
		ok = dui.pasteEntityDataTo(paste, de)
	}
	if ok {
		w.ed.History().CommitTransaction()
		dui.reload()
	} else {
		w.ed.History().CancelTransaction()
	}
}

func (dui *WorkspaceDetailsUI) pasteEntityData(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.pasteEntityData").End()
	paste := dui.copiedEntityData.Value()
	if paste == nil {
		slog.Warn("nothing copied to paste")
		return
	}
	_, data, ok := dui.entityDataForElement(e)
	if !ok {
		slog.Warn("could not find the entity data on the target")
		return
	}
	dui.pasteEntityDataTo(paste, data)
}

func (dui *WorkspaceDetailsUI) pasteEntityDataTo(src, dst *entity_data_binding.EntityDataEntry) bool {
	if src.BoundData == nil || dst.BoundData == nil {
		return false
	}
	if src.Gen.RegisterKey != dst.Gen.RegisterKey {
		slog.Warn("the copied data doesn't match the target", "key", src.Gen.RegisterKey)
		return false
	}
	if len(dst.Fields) != len(src.Fields) {
		slog.Warn("the copied data field count doesn't match for the paste", "dst", len(dst.Fields), "src", len(src.Fields))
		return false
	}
	for i := range dst.Fields {
		if src.Fields[i].Type != dst.Fields[i].Type {
			slog.Warn("the copied data field type doesn't match for the paste", "dst", dst.Fields[i].Type, "src", src.Fields[i].Type)
			return false
		}
	}
	v := reflect.ValueOf(dst.BoundData).Elem()
	for i, field := range dst.Fields {
		dst.SetField(field.Idx, src.FieldValue(src.Fields[i].Idx))
		if r, ok := dui.TargetedElementValueReload[v.Field(field.Idx)]; ok {
			r()
		}
	}
	slog.Info("pasted entity data values")
	return true
}

func (dui *WorkspaceDetailsUI) copyEntityData(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.copyEntityData").End()
	_, data, ok := dui.entityDataForElement(e)
	if !ok {
		slog.Warn("could not find the entity data on the target")
		return
	}
	dui.copiedEntityData = weak.Make(data)
	slog.Info("copied entity data values")
}

func (dui *WorkspaceDetailsUI) removeEntityData(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.removeEntityData").End()
	entity, data, ok := dui.entityDataForElement(e)
	if !ok {
		return
	}
	h := &EntityDataDetachHistory{
		DetailsWorkspace: dui,
		Entity:           entity,
		Data:             data,
	}
	dui.workspace.Value().ed.History().Add(h)
	h.Redo()
}

func componentTitle(name string, g codegen.GeneratedType) string {
	if g.RegisterKey == motionComponent.BindingKey() {
		return "Motion FX"
	}
	if g.Lua != nil {
		return name + " (Lua)"
	}
	if strings.HasPrefix(g.PkgPath, "kaijuengine.com/engine_entity_data/") {
		return name
	}
	return name + " (Go)"
}

type componentChoice struct {
	id, label string
}

// The display name can change without changing the attachment key. Use
// package or source paths to distinguish scripts with the same display name.
func componentChoices(all []codegen.GeneratedType) []componentChoice {
	choices := make([]componentChoice, len(all))
	counts := make(map[string]int, len(all))
	for i, g := range all {
		name := g.Name
		if g.Lua != nil {
			if schema, err := g.ComponentSchema(); err == nil {
				name = schema.Name
			}
		}
		label := componentTitle(name, g)
		counts[label]++
		choices[i] = componentChoice{id: g.RegisterKey, label: label}
	}
	for i, g := range all {
		if counts[choices[i].label] > 1 {
			path := g.PkgPath
			if g.Lua != nil {
				path = g.Lua.Path
			}
			choices[i].label += "  ·  " + path
		}
	}
	slices.SortFunc(choices, func(a, b componentChoice) int {
		return strings.Compare(a.label, b.label)
	})
	return choices
}

func (dui *WorkspaceDetailsUI) reloadDataList(all []codegen.GeneratedType) {
	defer tracing.NewRegion("WorkspaceDetailsUI.reloadDataList").End()
	choices := componentChoices(all)
	list := dui.entityDataList
	for len(list.Children) > len(choices)+1 {
		dui.doc.RemoveElementWithoutApplyStyles(list.Children[len(list.Children)-1])
	}
	if missing := len(choices) + 1 - len(list.Children); missing > 0 {
		dui.doc.DuplicateElementRepeat(dui.entityDataListTemplate, missing)
	}
	for i, choice := range choices {
		row := list.Children[i+1]
		row.SetAttribute("data-component-id", choice.id)
		row.SetAttribute("title", choice.id)
		row.InnerLabel().SetText(choice.label)
	}
	if dui.entityDataSelectorOverlay.UI.IsActive() {
		dui.filterEntityDataList(dui.entityDataSearch.UI.ToInput().Text())
	}
}

func (dui *WorkspaceDetailsUI) focusRename() {
	input := dui.detailsName.UI.ToInput()
	input.Focus()
	input.SelectAll()
}

func (dui *WorkspaceDetailsUI) entityDataForElement(e *document.Element) (*editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry, bool) {
	defer tracing.NewRegion("WorkspaceDetailsUI.entityDataForElement").End()
	bindIdx, err := strconv.Atoi(e.Attribute("data-bindidx"))
	if err != nil {
		return nil, nil, false
	}
	sel := dui.selection()
	if len(sel) == 0 {
		return nil, nil, false
	}
	entity := sel[0]
	if bindIdx < 0 || bindIdx >= len(entity.DataBindings()) {
		return nil, nil, false
	}
	return entity, entity.DataBindings()[bindIdx], true
}

func (dui *WorkspaceDetailsUI) update() {
	defer tracing.NewRegion("WorkspaceDetailsUI.update").End()
	sel := dui.selection()
	dui.motionPreview.update(dui.workspace.Value(), sel)
	if len(sel) == 0 {
		return
	}
	e := sel[len(sel)-1]
	if len(sel) == 1 {
		draw, _ := e.StageData.ShaderData.(*rendering.PropertyDrawInstance)
		if draw != dui.propertyDraw || draw != nil && draw.PropertyRevision() != dui.propertyRevision {
			dui.reload()
			return
		}
	}
	p := e.Transform.Position()
	r := e.Transform.Rotation()
	s := e.Transform.Scale()
	if !dui.previousPosition.Equals(p) {
		dui.previousPosition = p
		dui.detailsPosX.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousPosition.X(), 3))
		dui.detailsPosY.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousPosition.Y(), 3))
		dui.detailsPosZ.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousPosition.Z(), 3))
	}
	if !dui.previousRotation.Equals(r) {
		dui.previousRotation = r
		dui.detailsRotX.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousRotation.X(), 3))
		dui.detailsRotY.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousRotation.Y(), 3))
		dui.detailsRotZ.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousRotation.Z(), 3))
	}
	if !dui.previousScale.Equals(s) {
		dui.previousScale = s
		dui.detailsScaleX.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousScale.X(), 3))
		dui.detailsScaleY.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousScale.Y(), 3))
		dui.detailsScaleZ.UI.ToInput().SetTextWithoutEvent(
			klib.FormatFloatToNDecimals(dui.previousScale.Z(), 3))
	}
}

func (dui *WorkspaceDetailsUI) selectAnimationNames(g *entity_data_binding.EntityDataEntry) []string {
	defer tracing.NewRegion("WorkspaceDetailsUI.selectAnimationNames").End()
	v := g.FieldValueByName("MeshId")
	if v == nil {
		return []string{}
	}
	id, ok := v.(content_id.Mesh)
	if id == "" || !ok {
		return []string{}
	}
	km, err := kaiju_mesh.ReadMesh(string(id), dui.workspace.Value().Host)
	if err != nil {
		return []string{}
	}
	out := make([]string, 0, len(km.Animations))
	for i := range km.Animations {
		out = append(out, km.Animations[i].Name)
	}
	return out
}

func (dui *WorkspaceDetailsUI) selectSpriteKeys(g *entity_data_binding.EntityDataEntry) []string {
	defer tracing.NewRegion("WorkspaceDetailsUI.selectSpriteKeys").End()
	id, ok := g.FieldValueByName("TextureId").(content_id.Texture)
	if !ok || id == "" {
		return nil
	}
	cc, err := dui.workspace.Value().ed.Cache().Read(string(id))
	if err != nil || cc.Config.Texture == nil || len(cc.Config.Texture.Sprites) == 0 {
		return nil
	}
	out := make([]string, 0, len(cc.Config.Texture.Sprites)+1)
	out = append(out, "")
	for _, sp := range cc.Config.Texture.Sprites {
		out = append(out, sp.Key)
	}
	return out
}

func (dui *WorkspaceDetailsUI) selectSpriteClipNames(g *entity_data_binding.EntityDataEntry) []string {
	defer tracing.NewRegion("WorkspaceDetailsUI.selectSpriteClipNames").End()
	id, ok := g.FieldValueByName("TextureId").(content_id.Texture)
	if !ok || id == "" {
		return nil
	}
	cc, err := dui.workspace.Value().ed.Cache().Read(string(id))
	if err != nil || cc.Config.Texture == nil || len(cc.Config.Texture.Animations) == 0 {
		return nil
	}
	out := make([]string, 0, len(cc.Config.Texture.Animations)+1)
	out = append(out, "")
	for _, anim := range cc.Config.Texture.Animations {
		out = append(out, anim.Name)
	}
	return out
}

func toInt(str string) int64 {
	defer tracing.NewRegion("stage_workspace.toInt").End()
	if str == "" {
		return 0
	}
	if i, err := strconv.ParseInt(str, 10, 64); err == nil {
		return i
	}
	return 0
}

func toUint(str string) uint64 {
	defer tracing.NewRegion("stage_workspace.toUint").End()
	if str == "" {
		return 0
	}
	if i, err := strconv.ParseUint(str, 10, 64); err == nil {
		return i
	}
	return 0
}

func toFloat(str string) float64 {
	defer tracing.NewRegion("stage_workspace.toFloat").End()
	if str == "" {
		return 0
	}
	if f, err := strconv.ParseFloat(str, 64); err == nil {
		return f
	}
	return 0
}

// Prerequisite:
// document.Element must have a `data-copypaste` attribute which would represent The
// target attribute which need's to be copied
func (dui *WorkspaceDetailsUI) copyAttribute(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.copyAttribute").End()
	w := dui.workspace.Value()
	if w == nil {
		slog.Error("WorkspaceDetailsUI.copyAttribute workspace ptr is nil")
		return
	}
	sel := dui.selection()

	fieldToCopy := copyPasteStrToKindMap[e.Attribute(copyPasteDataAttr)]
	switch fieldToCopy {
	case entityPosition:
		dui.copiedAttribute = sel[0].Transform.Position()
	case entityRotation:
		dui.copiedAttribute = sel[0].Transform.Rotation()
	case entityScale:
		dui.copiedAttribute = sel[0].Transform.Scale()
	case entityName:
		dui.copiedAttribute = sel[0].Name()
	}

	slog.Info("entity", "field to copy", fieldToCopy, "copied", dui.copiedAttribute)
}

// Prerequisite:
// document.Element must have a `data-copypaste` attribute which would represent The
// target attribute where it needs to be pasted
func (dui *WorkspaceDetailsUI) pasteAttribute(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.pasteAttribute").End()

	if dui.copiedAttribute == nil {
		slog.Error("WorkspaceDetailsUI:pasteAttribute copied value is nil")
		return
	}

	w := dui.workspace.Value()
	if w == nil {
		slog.Error("WorkspaceDetailsUI:pasteAttribute workspace ptr is nil")
		return
	}
	sel := dui.selection()

	pasteToField := copyPasteStrToKindMap[e.Attribute(copyPasteDataAttr)]
	var history memento.Memento
	switch pasteToField {
	case entityPosition, entityRotation, entityScale:
		value, ok := dui.copiedAttribute.(matrix.Vec3)
		if !ok || len(sel) == 0 {
			return
		}
		t := &sel[0].Transform
		get, set := t.Position, t.SetPosition
		switch pasteToField {
		case entityRotation:
			get, set = t.Rotation, t.SetRotation
		case entityScale:
			get, set = t.Scale, t.SetScale
		}
		manager := w.stageView.Manager()
		change := &detailsDataChangeHistory{
			ValueChangeProcedure: func(v reflect.Value) {
				set(v.Interface().(matrix.Vec3))
				manager.OnTransformsChanged.Execute()
			},
			From: get(),
			To:   value,
		}
		change.Redo()
		history = change
	case entityName:
		if fieldMap[pasteToField] == reflect.TypeOf(sel[0].Name()).Kind() {
			newName := dui.copiedAttribute.(string)
			history = &detailSetNameHistory{
				w:        dui,
				nextName: newName,
				entities: []*editor_stage_manager.StageEntity{sel[0]},
				prevName: []string{sel[0].Name()},
			}
			sel[0].SetName(newName)
			w.hierarchyUI.updateEntityName(sel[0].StageData.Description.Id, newName)
			dui.detailsName.UI.ToInput().SetText(newName)
		}
	default:
		slog.Info("data type is not registered")
		return
	}

	if history == nil {
		slog.Warn(fmt.Sprintf("History not created for Changing -> %s", e.Attribute(copyPasteDataAttr)))
	}

	w.ed.History().Add(history)

	slog.Info("pasting ", "data", dui.copiedAttribute)
}

func (dui *WorkspaceDetailsUI) onRightClick(e *document.Element) {
	defer tracing.NewRegion("WorkspaceDetailsUI.onRightClick").End()

	valToCopy := e.Attribute(copyPasteDataAttr)
	options := []context_menu.ContextMenuOption{}
	if len(valToCopy) > 0 {
		options = append(options, context_menu.ContextMenuOption{
			Label: fmt.Sprintf("Copy %s Attribute", valToCopy),
			Call:  func() { dui.copyAttribute(e) },
		})
	}

	if dui.copiedAttribute != nil {
		kind, ok := copyPasteStrToKindMap[valToCopy]
		if !ok {
			slog.Warn(fmt.Sprintf("%s is not a registered type", valToCopy))
		} else {
			if fieldMap[kind] == reflect.TypeOf(dui.copiedAttribute).Kind() {
				options = append(options, context_menu.ContextMenuOption{
					Label: "Paste Attribute",
					Call:  func() { dui.pasteAttribute(e) },
				})
			} else {
				options = append(options, context_menu.ContextMenuOption{
					Label: fmt.Sprintf("Paste not possible (Type %s != %s)", fieldMap[kind], reflect.TypeOf(dui.copiedAttribute).Kind()),
					Call:  func() {},
				})
			}
		}
	}

	w := dui.workspace.Value()
	w.ed.BlurInterface()
	context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.ed.FocusInterface)
}
