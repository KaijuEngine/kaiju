//go:build !masterServer

package bootstrap

import (
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
)

type titledGame struct {
	GameInterface
	title string
}

func (g titledGame) WindowTitle() string { return g.title }

type positionedGame struct {
	GameInterface
	width, height, x, y int
}

func (g positionedGame) WindowGeometry() (int, int, int, int) {
	return g.width, g.height, g.x, g.y
}

func TestGameWindow(t *testing.T) {
	defaults := initialWindow{build.Title.String(), engine.DefaultWindowWidth, engine.DefaultWindowHeight, -1, -1}
	both := struct {
		titledGame
		WindowGeometryProvider
	}{titledGame{title: "Demo"}, positionedGame{nil, 640, 480, 0, 20}}
	for _, tc := range []struct {
		name string
		game GameInterface
		want initialWindow
	}{
		{"no providers", struct{ GameInterface }{}, defaults},
		{"both providers", both, initialWindow{"Demo", 640, 480, 0, 20}},
		{"empty title", titledGame{}, defaults},
		{"title only", titledGame{title: "Demo"}, initialWindow{"Demo", defaults.width, defaults.height, -1, -1}},
		{"default width", positionedGame{nil, 0, 480, -1, 0}, initialWindow{defaults.title, defaults.width, 480, -1, 0}},
		{"default height", positionedGame{nil, 640, -1, 80, -2}, initialWindow{defaults.title, 640, defaults.height, 80, -2}},
	} {
		if got := gameWindow(tc.game); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
