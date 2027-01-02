package gameplay

import (
	"kaijuengine.com/bootstrap"
	"kaijuengine.com/engine"
	"reflect"
	"testing"
)

func TestRegression(t *testing.T) {
	g := &Game{Files: map[string][]byte{"map": []byte("west")}}
	var app bootstrap.GameInterface = g
	h := new(engine.Host)
	app.Launch(h)
	if g.host != h || !reflect.DeepEqual(app.PluginRegistry(), []reflect.Type{reflect.TypeOf(Player{})}) {
		t.Error("launch or registry")
	}
	db, e := app.ContentDatabase()
	if e != nil || db == nil {
		t.Fatal("database")
	}
	v, e := db.ReadText("map")
	if e != nil || v != "west" || db.Exists("missing") {
		t.Fatal(v, e)
	}
	if _, e = db.Read("other"); e == nil {
		t.Error("missing")
	}
}
