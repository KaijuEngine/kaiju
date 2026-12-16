package authoring

import (
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
)

func TestBlenderInvalidMetadata(t *testing.T) {
	for name, test := range map[string]struct {
		props args
		want  string
	}{
		"unknown":          {args{"script": "os.execute"}, "unknown property"},
		"invalid flag":     {args{"collision.autoBounds": 1}, "must be boolean"},
		"invalid role":     {args{"role": " "}, "role"},
		"invalid many":     {args{"role": "Start", "many": 1}, "must be boolean"},
		"missing role":     {args{"many": true}, "requires kaiju.role"},
		"missing geometry": {args{"collision.autoBounds": true}, "needs a mesh"},
	} {
		t.Run(name, func(t *testing.T) {
			d := new(Document)
			_, err := d.modelMetadata(t.Context(), []db.ModelNode{{Name: "Bad", Properties: test.props}}, nil)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("want %q, got %v", test.want, err)
			}
		})
	}
}
