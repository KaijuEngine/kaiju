/******************************************************************************/
/* play_music_entity_data.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_audio

import (
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
)

var musicBindingKey = pod.QualifiedNameForLayout(PlayMusicEntityData{})

func init() {
	engine.RegisterEntityData(PlayMusicEntityData{})
}

func MusicBindingKey() string {
	return musicBindingKey
}

type PlayMusicEntityData struct {
	MusicId content_id.Music
	Loop    bool
	Volume  float32 `clamp:"1,0,1" tip:"Gain relative to the category volume"`
	Trigger string  `tip:"Leave blank for autoplay or enter a game event name"`
}

func (c PlayMusicEntityData) Init(e *engine.Entity, host *engine.Host) {
	if host.Audio() == nil || c.MusicId == "" {
		return
	}
	clip, err := host.Audio().LoadMusic(host.AssetDatabase(), string(c.MusicId))
	if err != nil {
		slog.Error("failed to load music clip", "id", c.MusicId, "error", err)
		return
	}
	player := &Player{Clip: clip, loop: c.Loop, volume: c.Volume, trigger: c.Trigger}
	player.attach(host, e, MusicBindingKey())
}
