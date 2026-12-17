/******************************************************************************/
/* play_music_entity_data.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_audio

import (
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
	MusicId content_id.Music `tip:"Choose the music track this entity plays automatically or on its named trigger."`
	Loop    bool             `tip:"Restart the music track each time it reaches the end."`
	Volume  float32          `clamp:"1,0,1" tip:"Gain relative to the category volume"`
	Trigger string           `tip:"Leave blank for autoplay or enter a game event name"`
}

func (c PlayMusicEntityData) Init(e *engine.Entity, host *engine.Host) {
	player := &Player{loop: c.Loop, volume: c.Volume, trigger: c.Trigger}
	player.load(host, e, string(c.MusicId), false)
}
