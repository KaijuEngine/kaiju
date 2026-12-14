package effects

import "kaijuengine.com/vfx"

func (b *Playback) CheckpointBytes() int64                   { return b.player.CheckpointBytes() }
func (b *Playback) CaptureCheckpoint(c *vfx.Checkpoint) bool { return b.player.CaptureCheckpoint(c) }
func (b *Playback) RestoreCheckpoint(c *vfx.Checkpoint) bool {
	if !b.player.RestoreCheckpoint(c) {
		return false
	}
	b.sync()
	return true
}
