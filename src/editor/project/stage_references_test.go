package project

import (
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/content_id"
)

func TestStageReferenceLaunchCheck(t *testing.T) {
	p := guidProject(t)
	s := stages.Stage{Id: "bank", Entities: []stages.EntityDescription{
		{Id: "holder", DataBinding: []stages.EntityDataBinding{{
			RegistraionKey: referenceKey,
			Fields:         map[string]any{"Role": "Vault", "Target": "door"},
		}}},
	}}
	data := func() string {
		t.Helper()
		raw, err := json.Marshal(s.ToMinimized())
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	path := guidAsset(t, p, "Stage", s.Id, data(), "")
	if err := p.ValidateStageReferences(s.Id); err == nil || !strings.Contains(err.Error(), "Vault") {
		t.Fatal(err)
	}
	s.Entities = append(s.Entities, stages.EntityDescription{Id: "door"})
	guidWrite(t, p, path, data())
	if err := p.ValidateStageReferences(s.Id); err != nil {
		t.Fatal(err)
	}
}

func TestStageReferenceConstraints(t *testing.T) {
	fields := map[string]any{"Role": "Loot", "Target": engine.EntityId("prize"), "Component": "example.Prize", "Trigger": "win"}
	sound := map[string]any{"Trigger": "wrong", "SoundId": content_id.Sound("clip")}
	s := stages.Stage{Entities: []stages.EntityDescription{
		{Id: "link", DataBinding: []stages.EntityDataBinding{{RegistraionKey: referenceKey, Fields: fields}}},
		{Id: "vault", Children: []stages.EntityDescription{{Id: "prize", Name: "Prize", DataBinding: []stages.EntityDataBinding{{RegistraionKey: referenceComponents["sound"], Fields: sound}}}}},
	}}
	check := func(want string) {
		t.Helper()
		ss := s.ToMinimized()
		result := CheckStageReferences(ss)
		if want == "" {
			if !result.Valid || result.Err() != nil || len(result.Roles["Loot"]) != 1 {
				t.Fatal(result)
			}
			return
		}
		if result.Valid || !strings.Contains(result.Err().Error(), want) || result.Issues[0].ID != "link" {
			t.Fatal(want, result)
		}
		raw, err := json.Marshal(ss)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := stageBindings(nil).stageArchiveSerializer(nil, raw); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal("archive gate", err)
		}
	}
	check("example.Prize")
	target := &s.Entities[1].Children[0]
	target.DataBinding = append(target.DataBinding, stages.EntityDataBinding{RegistraionKey: "example.Prize"})
	check("win")
	sound["Trigger"] = "win"
	check("")
	sound["SoundId"] = content_id.Sound("")
	check("win")
	fields["Trigger"] = ""
	fields["Target"] = "prize"
	check("")
	fields["Role"] = " "
	check("role")
	fields["Role"] = "Loot"
	fields["Target"] = ""
	check("target")
	fields["Target"] = "deleted"
	check("missing")
	fields["Target"] = "prize"
	s.Entities = append(s.Entities, *target)
	check("ambiguous")
}
