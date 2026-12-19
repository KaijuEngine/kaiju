package project

import (
	"bytes"
	"encoding/json"
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	audio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
)

type StageReferenceIssue struct {
	ID      string `json:"id"`
	Role    string `json:"role"`
	Message string `json:"message"`
}

type StageReferenceReport struct {
	Valid  bool                         `json:"valid"`
	Roles  map[string][]engine.EntityId `json:"roles"`
	Issues []StageReferenceIssue        `json:"issues"`
}

func (r StageReferenceReport) Err() error {
	if len(r.Issues) == 0 {
		return nil
	}
	first := r.Issues[0]
	return fmt.Errorf("Stage Reference %s, role %q: %s", first.ID, first.Role, first.Message)
}

var referenceKey = pod.QualifiedNameForLayout(gameplay.StageReference{})
var referenceComponents = map[string]string{
	"sound":  audio.SoundBindingKey(),
	"music":  audio.MusicBindingKey(),
	"camera": camera.BindingKey(),
}

// CheckStageReferences works on the authoring snapshot before packaging strips
// component names. IDs may refer to siblings or to later roots.
func CheckStageReferences(s stages.StageJson) StageReferenceReport {
	report := StageReferenceReport{Valid: true, Roles: map[string][]engine.EntityId{}, Issues: []StageReferenceIssue{}}
	type assignment struct {
		id  string
		ref gameplay.StageReference
	}
	var refs []assignment
	byID := map[engine.EntityId]*stages.EntityDescriptionJson{}
	var visit func([]stages.EntityDescriptionJson)
	visit = func(list []stages.EntityDescriptionJson) {
		for i := range list {
			e := &list[i]
			id := engine.EntityId(e.Id)
			if _, exists := byID[id]; exists {
				byID[id] = nil
			} else {
				byID[id] = e
			}
			count := 0
			for _, b := range e.DataBinding {
				if b.RegistraionKey != referenceKey {
					continue
				}
				count++
				var ref gameplay.StageReference
				ref.Role, _ = b.Fields["Role"].(string)
				ref.Many, _ = b.Fields["Many"].(bool)
				ref.Component, _ = b.Fields["Component"].(string)
				ref.Trigger, _ = b.Fields["Trigger"].(string)
				switch id := b.Fields["Target"].(type) {
				case string:
					ref.Target = engine.EntityId(id)
				case engine.EntityId:
					ref.Target = id
				}
				if count > 1 {
					report.Issues = append(report.Issues, StageReferenceIssue{e.Id, ref.Role, "use one Stage Reference per entity"})
				}
				refs = append(refs, assignment{e.Id, ref})
			}
			visit(e.Children)
		}
	}
	visit(s.Entities)
	index := make(gameplay.ReferenceIndex)
	for _, a := range refs {
		ref := a.ref
		err := index.Add(ref)
		if err == nil {
			target, exists := byID[ref.Target]
			switch {
			case !exists:
				err = fmt.Errorf("target %q is missing", ref.Target)
			case target == nil:
				err = fmt.Errorf("target ID %q is ambiguous", ref.Target)
			default:
				err = checkTarget(target, ref)
			}
		}
		if err != nil {
			report.Issues = append(report.Issues, StageReferenceIssue{a.id, ref.Role, err.Error()})
			continue
		}
		report.Roles[ref.Role] = append(report.Roles[ref.Role], ref.Target)
	}
	report.Valid = len(report.Issues) == 0
	return report
}

func checkTarget(target *stages.EntityDescriptionJson, r gameplay.StageReference) error {
	key := r.Component
	if alias := referenceComponents[key]; alias != "" {
		key = alias
	}
	return checkTargetKey(target, r, key)
}

func checkTargetKey(target *stages.EntityDescriptionJson, r gameplay.StageReference, key string) error {
	count := 0
	triggered := false
	for _, b := range target.DataBinding {
		if b.RegistraionKey == key {
			count++
		}
		if r.Trigger == "" || b.Fields["Trigger"] != r.Trigger {
			continue
		}
		switch b.RegistraionKey {
		case audio.SoundBindingKey():
			triggered = triggered || hasClip(b.Fields["SoundId"])
		case audio.MusicBindingKey():
			triggered = triggered || hasClip(b.Fields["MusicId"])
		}
	}
	if key != "" && count != 1 {
		return fmt.Errorf("target %q (%s) needs one %q component, found %d", target.Name, target.Id, r.Component, count)
	}
	if r.Trigger != "" && !triggered {
		return fmt.Errorf("target %q (%s) needs an audio clip with trigger %q", target.Name, target.Id, r.Trigger)
	}
	return nil
}

func hasClip(id any) bool { return id != nil && fmt.Sprint(id) != "" }

// ValidateStageReferences checks the requested launch stage. Other stages may be works in progress.
func (p *Project) ValidateStageReferences(id string) error {
	return p.validateStageReferences(id, p.EntityData())
}

func (p *Project) validateStageReferences(id string, bindings ComponentBindings) error {
	cc, err := p.cacheDatabase.Read(id)
	if err != nil {
		return err
	}
	if cc.Missing || cc.Config.Type != "Stage" {
		return fmt.Errorf("missing stage %q", id)
	}
	raw, err := p.fileSystem.ReadFile(cc.ContentPath())
	if err != nil {
		return err
	}
	if !bytes.Contains(raw, []byte(referenceKey)) && !hasAnimationBindings(raw) {
		return nil
	}
	var s stages.StageJson
	if err := json.Unmarshal(raw, &s); err != nil {
		return err
	}
	if err := CheckStageReferences(s).Err(); err != nil {
		return fmt.Errorf("%s: %w", cc.Path, err)
	}
	if err := CheckStageAnimations(s, bindings, LoadAnimations(p.FileSystem(), p.CacheDatabase())); err != nil {
		return fmt.Errorf("%s: %w", cc.Path, err)
	}
	return nil
}
