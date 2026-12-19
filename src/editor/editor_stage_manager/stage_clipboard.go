/******************************************************************************/
/* stage_clipboard.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_manager

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/platform/profiler/tracing"
)

const (
	stageClipboardKind    = "kaiju.stage-selection"
	stageClipboardVersion = 1
)

// stageClipboardEntry is one top-level copied entity. ParentID records the
// parent at copy time so paste can restore the hierarchy; children ride
// along nested inside Description.
type stageClipboardEntry struct {
	ParentID    string                   `json:"parentId,omitempty"`
	Description stages.EntityDescription `json:"description"`
}

type stageClipboardPayload struct {
	Kind     string                `json:"kind"`
	Version  int                   `json:"version"`
	Entities []stageClipboardEntry `json:"entities"`
}

// SerializeSelection encodes the top-level selection as OS-clipboard text.
// It mirrors duplicate semantics: parents/children, transforms, locked
// flags and data bindings are preserved, and a selected parent subsumes
// its selected descendants.
func (m *StageManager) SerializeSelection() (string, error) {
	defer tracing.NewRegion("StageManager.SerializeSelection").End()
	if err := m.CheckStageReady(); err != nil {
		return "", err
	}
	payload := stageClipboardPayload{
		Kind:    stageClipboardKind,
		Version: stageClipboardVersion,
	}
	for _, e := range m.HierarchyRespectiveSelection() {
		if e == nil || e.IsDeleted() {
			continue
		}
		desc := m.entityToDescription(e)
		// RawDataBinding holds live bound Go objects; the saved
		// DataBinding entries carry everything import needs.
		stripClipboardRawData(&desc)
		entry := stageClipboardEntry{Description: desc}
		if parent := EntityToStageEntity(e.Parent); parent != nil {
			entry.ParentID = parent.StageData.Description.Id
		}
		payload.Entities = append(payload.Entities, entry)
	}
	if len(payload.Entities) == 0 {
		return "", errors.New("nothing is selected")
	}
	text, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("failed to serialize selection for clipboard: %w", err)
	}
	return string(text), nil
}

// PasteFromClipboardText imports a payload produced by SerializeSelection.
// Every paste regenerates entity IDs and rewrites references, so pasting
// the same clipboard contents repeatedly never collides. All imports run
// in one history transaction (publishEntity records each spawn); a
// missing parent falls back to the stage root. Returns the pasted
// top-level entities, or an error if nothing could be pasted.
func (m *StageManager) PasteFromClipboardText(text string, proj *project.Project) ([]*StageEntity, error) {
	defer tracing.NewRegion("StageManager.PasteFromClipboardText").End()
	if err := m.CheckStageReady(); err != nil {
		return nil, err
	}
	if proj == nil {
		return nil, errors.New("project is required to paste")
	}
	if m.history == nil {
		return nil, errors.New("stage history is not available")
	}
	payload, err := decodeStageClipboard(text)
	if err != nil {
		return nil, err
	}
	m.history.BeginTransaction()
	defer m.history.CommitTransaction()
	m.ClearSelection()
	pasted := make([]*StageEntity, 0, len(payload.Entities))
	for i := range payload.Entities {
		entry := &payload.Entities[i]
		desc := entry.Description
		regenerateEntityIdsAndRewriteReferences(&desc, proj)
		var parent *StageEntity
		if entry.ParentID != "" {
			if p, ok := m.EntityById(entry.ParentID); ok && !p.IsDeleted() {
				parent = p
			}
		}
		e, err := m.importEntityByDescription(m.host, proj, parent, &desc)
		if err != nil {
			slog.Error("failed to paste stage entity", "error", err)
			continue
		}
		m.SelectEntity(e)
		pasted = append(pasted, e)
	}
	if len(pasted) == 0 {
		return nil, errors.New("clipboard contained no pasteable stage entities")
	}
	return pasted, nil
}

// HasStageClipboardPayload reports whether text is a valid stage-selection
// clipboard payload, without importing anything.
func (m *StageManager) HasStageClipboardPayload(text string) bool {
	_, err := decodeStageClipboard(text)
	return err == nil
}

func decodeStageClipboard(text string) (stageClipboardPayload, error) {
	var payload stageClipboardPayload
	if strings.TrimSpace(text) == "" {
		return payload, errors.New("clipboard is empty")
	}
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		return payload, fmt.Errorf("clipboard does not contain a stage selection: %w", err)
	}
	if payload.Kind != stageClipboardKind || payload.Version != stageClipboardVersion || len(payload.Entities) == 0 {
		return payload, errors.New("clipboard does not contain a stage selection")
	}
	for i := range payload.Entities {
		if payload.Entities[i].Description.Id == "" {
			return payload, errors.New("clipboard stage selection is invalid")
		}
	}
	return payload, nil
}

func stripClipboardRawData(desc *stages.EntityDescription) {
	desc.RawDataBinding = nil
	for i := range desc.Children {
		stripClipboardRawData(&desc.Children[i])
	}
}
