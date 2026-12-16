package stage_workspace

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/matrix"
)

func (w *StageWorkspace) recordSoundRadius(d *entity_data_binding.EntityDataEntry, from, to float32) {
	w.ed.History().Add(&detailsDataChangeHistory{
		From: from, To: to, ValueChangeProcedure: func(value reflect.Value) {
			d.SetFieldByName("Radius", value.Interface())
			w.detailsUI.reload()
		},
	})
	w.detailsUI.reload()
}

func (w *StageWorkspace) audioMarkerLabel(e *editor_stage_manager.StageEntity, details bool) string {
	label := e.Name()
	for _, entry := range e.DataBindings() {
		if !isAudioBinding(entry) {
			continue
		}
		field := "SoundId"
		if entry.Gen.RegisterKey == stageaudio.MusicBindingKey() {
			field = "MusicId"
		}
		if cc, err := w.ed.Cache().Read(fmt.Sprint(entry.FieldValueByName(field))); err == nil {
			label += " · " + cc.Config.Name
		} else {
			label += " · Missing clip"
		}
		if !details {
			break
		}
		trigger, _ := entry.FieldValueByName("Trigger").(string)
		if trigger == "" {
			trigger = "Autoplay"
		}
		label += " · " + trigger
		if loop, _ := entry.FieldValueByName("Loop").(bool); loop {
			label += " · Loop"
		}
		if gain, ok := entry.FieldValueByName("Volume").(float32); ok {
			label += fmt.Sprintf(" · Gain %.2f", gain)
		}
		if field == "SoundId" {
			if radius, _ := entry.FieldValueByName("Radius").(float32); radius > 0 {
				label += fmt.Sprintf(" · Radius %.2f", radius)
			} else {
				label += " · Global"
			}
			if delay, _ := entry.FieldValueByName("DelaySeconds").(float32); delay > 0 {
				label += fmt.Sprintf(" · Delay %.2fs", delay)
			}
		}
	}
	return label
}

func (w *StageWorkspace) chooseAudioSource(stack []*editor_stage_manager.StageEntity, mode editor_stage_manager.SelectionMode) bool {
	options := make([]context_menu.ContextMenuOption, 0, len(stack))
	for i, e := range stack {
		options = append(options, context_menu.ContextMenuOption{
			Label: fmt.Sprintf("%d. %s", i+1, w.audioMarkerLabel(e, false)),
			Call: func() {
				if w.isOpen && !e.IsDestroyed() && !e.IsDeleted() && !e.IsLocked() && e.IsActive() {
					w.stageView.Manager().SelectEntities([]*editor_stage_manager.StageEntity{e}, mode)
				}
			},
		})
	}
	w.ed.BlurInterface()
	_, err := context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.ed.FocusInterface)
	return err == nil
}

func (w *StageWorkspace) CreateNewAudio(music bool) (*editor_stage_manager.StageEntity, bool) {
	if music {
		return w.createDataBoundEntity("Music", stageaudio.MusicBindingKey())
	}
	return w.createDataBoundEntity("Sound", stageaudio.SoundBindingKey())
}

func (w *StageWorkspace) spawnAudio(cc *content_database.CachedContent, point matrix.Vec3) {
	key, field := stageaudio.SoundBindingKey(), "SoundId"
	if cc.Config.Type == (content_database.Music{}).TypeName() {
		key, field = stageaudio.MusicBindingKey(), "MusicId"
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	e, ok := w.createDataBoundEntity(cc.Config.Name, key)
	if !ok {
		return
	}
	e.Transform.SetPosition(point)
	for _, entry := range e.DataBindingsByKey(key) {
		entry.SetFieldByName(field, cc.Id())
	}
	if selected := w.detailsUI.selection(); len(selected) == 1 && selected[0] == e {
		w.detailsUI.reload()
	}
}

func isAudioBinding(entry *entity_data_binding.EntityDataEntry) bool {
	return entry.BoundData != nil && (entry.Gen.RegisterKey == stageaudio.SoundBindingKey() || entry.Gen.RegisterKey == stageaudio.MusicBindingKey())
}

func (dui *WorkspaceDetailsUI) previewAudio(el *document.Element) {
	if _, entry, ok := dui.entityDataForElement(el); ok {
		if err := dui.workspace.Value().audition(entry); err != nil {
			slog.Warn("audio preview failed", "error", err)
		}
	}
}

// PreviewAudio auditions the first sound or music on the selected entity.
func (w *StageWorkspace) PreviewAudio() error {
	if selected := w.stageView.Manager().Selection(); len(selected) == 1 {
		for _, entry := range selected[0].DataBindings() {
			if isAudioBinding(entry) {
				return w.audition(entry)
			}
		}
	}
	return errors.New("select a single entity with a sound or music component")
}

func (w *StageWorkspace) audition(entry *entity_data_binding.EntityDataEntry) error {
	w.StopAudioPreview()
	if !isAudioBinding(entry) {
		return errors.New("expected a sound or music component")
	}
	a := w.Host.Audio()
	if a == nil {
		return errors.New("audio device unavailable")
	}
	field := "MusicId"
	sound := entry.Gen.RegisterKey == stageaudio.SoundBindingKey()
	if sound {
		field = "SoundId"
	}
	id := entry.FieldValueByName(field)
	if id == nil || fmt.Sprint(id) == "" {
		return errors.New("choose an audio asset first")
	}
	clip, err := a.LoadPreview(w.Host.AssetDatabase(), fmt.Sprint(id), sound)
	if err != nil {
		return err
	}
	volume, ok := entry.FieldValueByName("Volume").(float32)
	if !ok {
		volume = 1 // Older game bindings.
	}
	w.audioPreview = a.PlayWithGain(clip, volume)
	if w.audioPreview == 0 {
		return errors.New("could not start audio preview")
	}
	loop, _ := entry.FieldValueByName("Loop").(bool)
	a.SetLooping(w.audioPreview, loop)
	return nil
}

func (w *StageWorkspace) StopAudioPreview() {
	if w.audioPreview != 0 {
		if a := w.Host.Audio(); a != nil {
			a.Stop(w.audioPreview)
		}
		w.audioPreview = 0
	}
}
