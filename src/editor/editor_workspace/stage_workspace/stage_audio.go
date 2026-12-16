package stage_workspace

import (
	"errors"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	stageaudio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	"kaijuengine.com/matrix"
)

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
