/******************************************************************************/
/* project_references_entity_id_test.go                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"encoding/json"
	"reflect"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/content_id"
)

type referenceScanBindingData struct {
	Texture content_id.Texture
	Target  engine.EntityId
	Label   string
}

func TestFindEntityRefsTreatsEntityIdFieldsSeparatelyFromContentIds(t *testing.T) {
	typ := reflect.TypeOf(referenceScanBindingData{})
	fields := make([]reflect.StructField, typ.NumField())
	for i := range fields {
		fields[i] = typ.Field(i)
	}
	g := codegen.GeneratedType{
		Name:        "referenceScanBindingData",
		Type:        typ,
		Fields:      fields,
		RegisterKey: "test.referenceScanBindingData",
	}
	p := Project{
		entityDataMap: map[string]*codegen.GeneratedType{
			g.RegisterKey: &g,
		},
	}
	desc := stages.EntityDescription{
		Id: "entity",
		DataBinding: []stages.EntityDataBinding{{
			RegistraionKey: g.RegisterKey,
			Fields: map[string]any{
				"Texture": "shared-id",
				"Target":  "shared-id",
				"Label":   "shared-id",
			},
		}},
	}

	refs := p.findEntityRefs(&desc, "shared-id")

	if len(refs) != 1 {
		t.Fatalf("expected one entity reference group, got %d", len(refs))
	}
	if len(refs[0].SubReference) != 1 {
		t.Fatalf("expected only the content id field to be reported, got %d", len(refs[0].SubReference))
	}
	if refs[0].SubReference[0].Name != "Texture" {
		t.Fatalf("expected Texture content reference, got %q", refs[0].SubReference[0].Name)
	}
}

func TestUnresolvedComponentReferencesAreReportedButNeverRewritten(t *testing.T) {
	var p Project
	fields := map[string]any{"Texture": "old"}
	desc := stages.EntityDescription{
		DataBinding: []stages.EntityDataBinding{{RegistraionKey: "missing", Fields: fields}},
	}
	if refs := p.findEntityRefs(&desc, "old"); len(refs) != 1 || len(refs[0].SubReference) != 1 {
		t.Fatalf("lost possible reference in unresolved binding: %+v", refs)
	}
	walker := guidFields{project: &p, change: ContentGuidChange{From: "old", To: "new"}}
	walker.entity(map[string]any{"Data": []any{
		map[string]any{"RegistraionKey": "missing", "Fields": fields},
	}})
	if !walker.unknown || walker.changed || fields["Texture"] != "old" {
		t.Fatalf("failed to protect unresolved reference: %+v", fields)
	}
}

func TestReferencesFollowHistoricalKeysWithoutMigratingStage(t *testing.T) {
	g := codegen.GeneratedTypeFromValue("material", referenceScanBindingData{})
	g.Metadata = `{"version":3,"migrations":[{"from":1,"rename":{"old":"image"}},{"from":2,"rename":{"image":"Texture"}}]}`
	p := Project{entityDataMap: stageBindings{g.RegisterKey: &g}}
	fields := map[string]any{"old": "asset", "Label": "asset"}
	desc := stages.EntityDescription{DataBinding: []stages.EntityDataBinding{{RegistraionKey: g.RegisterKey, Fields: fields}}}
	if refs := p.findEntityRefs(&desc, "asset"); len(refs) != 1 || len(refs[0].SubReference) != 1 {
		t.Fatalf("references: %+v", refs)
	}
	w := guidFields{project: &p, change: ContentGuidChange{From: "asset", To: "updated"}}
	w.entity(map[string]any{"Data": []any{map[string]any{"RegistraionKey": g.RegisterKey, "Fields": fields}}})
	if w.unknown || !w.changed || fields["old"] != "updated" || fields["Label"] != "asset" || len(fields) != 2 {
		t.Fatalf("rewritten fields: %+v", fields)
	}
}

func TestNestedReferenceKinds(t *testing.T) {
	type links struct{ Rows []referenceScanBindingData }
	g := codegen.GeneratedTypeFromValue("links", links{})
	p := Project{entityDataMap: stageBindings{g.RegisterKey: &g}}
	original := map[string]any{"Target": "old", "Texture": "old", "Label": "old"}
	fields := map[string]any{"Rows": []any{original}}
	binding := stages.EntityDataBinding{RegistraionKey: g.RegisterKey, Fields: fields}
	d := stages.EntityDescription{DataBinding: []stages.EntityDataBinding{binding}}
	refs := p.findEntityRefs(&d, "old")
	if len(refs) != 1 || len(refs[0].SubReference) != 1 || refs[0].SubReference[0].Name != "Rows[1].Texture" {
		t.Fatal(refs)
	}
	w := guidFields{project: &p, change: ContentGuidChange{From: "old", To: "art"}}
	w.entity(map[string]any{"Data": []any{map[string]any{"RegistraionKey": "links", "Fields": fields}}})
	c, err := g.ComponentSchema()
	if err != nil {
		t.Fatal(err)
	}
	stages.RewriteBindingIDs(&binding, c, map[engine.EntityId]engine.EntityId{"old": "entity"})
	row := fields["Rows"].([]any)[0].(map[string]any)
	if row["Target"] != engine.EntityId("entity") || row["Texture"] != "art" || row["Label"] != "old" || original["Texture"] != "old" || original["Target"] != "old" {
		t.Fatal(row, original)
	}
}

func TestNestedTemplateLinksInRelease(t *testing.T) {
	type nestedTemplateLinks struct {
		Links []struct {
			Target engine.EntityId
			Label  string
		}
	}
	g := codegen.GeneratedTypeFromValue("template-links", nestedTemplateLinks{})
	defer pod.UnregisterGenerated(g.Pkg, g.Name)
	owner := stages.EntityDescription{Id: "owner", Children: []stages.EntityDescription{{Id: "child", DataBinding: []stages.EntityDataBinding{{
		RegistraionKey: g.RegisterKey, Fields: map[string]any{"Links": []any{map[string]any{"Target": "owner", "Label": "owner"}}},
	}}}}}
	raw, err := json.Marshal(owner)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := bindingsByID([]codegen.GeneratedType{g}).serializeHierarchy(nil, raw, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	desc, err := stages.EntityDescriptionArchiveDeserializer(archive)
	if err != nil {
		t.Fatal(err)
	}
	stages.RegenerateEntityIdsAndRewriteReferences(&desc)
	got := desc.Children[0].RawDataBinding[0].(nestedTemplateLinks).Links[0]
	if got.Target != engine.EntityId(desc.Id) || got.Target == "owner" || got.Label != "owner" {
		t.Fatal(got, desc.Id)
	}
}
