package content_workspace

import (
	"testing"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/klib"
)

func TestContentFilterCombinesTypeTagAndQuery(t *testing.T) {
	cc := content_database.CachedContent{Path: "Content/Trees/Cedar.glb"}
	cc.Config.Type = "Mesh"
	cc.Config.AddTag("foliage")
	types := klib.Set[string]{"Mesh": {}, "Texture": {}}
	tags := klib.Set[string]{"foliage": {}}
	if !matchesContent(&cc, "cedar folder:trees", types, tags) || matchesContent(&cc, "birch", types, tags) {
		t.Fatal("query must narrow matches")
	}
	if !excludesContent(&cc, nil, tags) || !excludesContent(&cc, types, nil) {
		t.Fatal("either excluded type or excluded tag should hide content")
	}
	delete(types, "Mesh")
	if matchesContent(&cc, "", types, tags) {
		t.Fatal("a matching tag must not bypass the type filter")
	}
}
