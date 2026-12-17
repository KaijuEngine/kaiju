/******************************************************************************/
/* play_sound_entity_data.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_audio

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
)

var soundBindingKey = pod.QualifiedNameForLayout(PlaySoundEntityData{})

func init() {
	engine.RegisterEntityData(PlaySoundEntityData{})
}

func SoundBindingKey() string {
	return soundBindingKey
}

type PlaySoundEntityData struct {
	SoundId      content_id.Sound `tip:"Choose the sound clip this entity plays automatically or on its named trigger."`
	DelaySeconds float32          `tip:"Wait this many seconds after a play request before starting the sound."`
	Loop         bool             `tip:"Repeat the sound when the clip ends until playback stops."`
	Volume       float32          `clamp:"1,0,1" tip:"Gain relative to the category volume"`
	Trigger      string           `tip:"Leave blank for autoplay or enter a game event name"`
	Radius       float32          `tip:"Fade to silence at this distance from the camera, zero for global"`
}

func (c PlaySoundEntityData) Init(e *engine.Entity, host *engine.Host) {
	player := &Player{loop: c.Loop, volume: c.Volume, trigger: c.Trigger, delay: c.DelaySeconds, radius: c.Radius}
	player.load(host, e, string(c.SoundId), true)
}
