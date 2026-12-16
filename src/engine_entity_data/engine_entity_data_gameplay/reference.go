package engine_entity_data_gameplay

import (
	"fmt"
	"strings"

	"kaijuengine.com/engine"
)

// StageReference gives a stage-local role to an entity without depending on its
// display name. Put it on a separate object to detect deletion of the target.
//
//kaiju:component
type StageReference struct {
	Role      string          `tip:"Unique role used by stages.Bind, for example Player"`
	Target    engine.EntityId `tip:"Pick the entity to bind to this role"`
	Many      bool            `tip:"Enable on every member of a list role, for example Guards"`
	Component string          `tip:"Optional required component ID, or sound, music or camera"`
	Trigger   string          `tip:"Optional required sound or music trigger on the target"`
}

func init() { engine.RegisterEntityData(StageReference{}) }

func (r StageReference) Init(e *engine.Entity, _ *engine.Host) {
	if !engine.HasComponent[StageReference](e) {
		engine.AddComponent(e, r)
	}
}

// ReferenceIndex checks role cardinality identically during authoring and load.
// The targets for a list follow stage traversal order.
type ReferenceIndex map[string]ReferenceGroup

type ReferenceGroup struct {
	Many    bool
	Targets []engine.EntityId
}

func (index ReferenceIndex) Add(r StageReference) error {
	if r.Role == "" || r.Role == "-" || strings.TrimSpace(r.Role) != r.Role {
		return fmt.Errorf("set a role without leading or trailing whitespace ('-' is reserved)")
	}
	if r.Target == "" {
		return fmt.Errorf("choose a target")
	}
	group, found := index[r.Role]
	if found && (!r.Many || !group.Many) {
		return fmt.Errorf("duplicate role, use a unique name or enable Many on all members")
	}
	for _, id := range group.Targets {
		if id == r.Target {
			return fmt.Errorf("repeated target %q", id)
		}
	}
	group.Many = r.Many
	group.Targets = append(group.Targets, r.Target)
	index[r.Role] = group
	return nil
}
