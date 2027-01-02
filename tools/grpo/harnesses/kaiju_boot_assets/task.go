package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"reflect"
)

type Player struct{ Score int }
type Game struct {
	Files map[string][]byte
	host  *engine.Host
}

func (g *Game) Launch(h *engine.Host)                     {}
func (g *Game) PluginRegistry() []reflect.Type            { return nil }
func (g *Game) ContentDatabase() (assets.Database, error) { return nil, nil }
