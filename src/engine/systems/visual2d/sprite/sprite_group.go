/******************************************************************************/
/* sprite_group.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package sprite

import (
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/klib"
)

type SpriteGroupId = int
type IndexedSprite struct {
	id      SpriteGroupId
	sprite  *Sprite
	updates bool
}

type SpriteGroup struct {
	nextId   int
	index    []*IndexedSprite
	updateId engine.UpdateId
}

func (g *SpriteGroup) Init(host *engine.Host) {
	for _, entry := range g.index {
		entry.sprite.unregisterUpdate()
	}
	// TODO:  Need to remove the update somewhere
	g.updateId = host.Updater.AddUpdate(g.update)
}

func (g *SpriteGroup) Reserve(count int) {
	g.index = klib.SliceSetCap(g.index, count)
}

func (g *SpriteGroup) Find(id SpriteGroupId) *Sprite {
	for i := range g.index {
		if g.index[i].id == id {
			return g.index[i].sprite
		}
	}
	return nil
}

// Add retains the original sprite so its entity, drawings and callbacks
// continue to reference the same transform. The group takes over animation.
func (g *SpriteGroup) Add(sprite *Sprite) SpriteGroupId {
	g.nextId++
	if g.updateId > 0 {
		sprite.unregisterUpdate()
	}
	entry := &IndexedSprite{
		id:      g.nextId,
		sprite:  sprite,
		updates: sprite.isSpriteSheet() || sprite.isFlipBook() || sprite.isUVAnimated(),
	}
	g.index = append(g.index, entry)
	return entry.id
}

func (g *SpriteGroup) AddBlank() *IndexedSprite {
	g.Add(&Sprite{})
	return g.index[len(g.index)-1]
}

func (g *SpriteGroup) Remove(id SpriteGroupId) {
	for i := range g.index {
		if g.index[i].id == id {
			g.index = slices.Delete(g.index, i, i+1)
			break
		}
	}
}

func (g *SpriteGroup) update(deltaTime float64) {
	for i := range g.index {
		if !g.index[i].updates {
			continue
		}
		g.index[i].sprite.update(deltaTime)
	}
}
