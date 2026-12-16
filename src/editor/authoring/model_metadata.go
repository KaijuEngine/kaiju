package authoring

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	refs "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
)

// Only allow role assignments and a box fit from untrusted node extras.
type modelProperties struct {
	role            string
	many, collision bool
}

func parseModelProperties(p args) (modelProperties, error) {
	var m modelProperties
	for key, v := range p {
		var ok bool
		switch key {
		case "role":
			if m.role, ok = v.(string); !ok || m.role == "" {
				return m, errors.New("kaiju.role needs a non-empty string")
			}
		case "many":
			if m.many, ok = v.(bool); !ok {
				return m, errors.New("kaiju.many must be boolean")
			}
		case "collision.autoBounds":
			if m.collision, ok = v.(bool); !ok {
				return m, errors.New("kaiju.collision.autoBounds must be boolean")
			}
		default:
			return m, fmt.Errorf("unknown property kaiju.%s", key)
		}
	}
	if _, set := p["many"]; set && m.role == "" {
		return m, errors.New("kaiju.many requires kaiju.role")
	}
	return m, nil
}

func (d *Document) previewModelMetadata(ctx context.Context, p *db.ProjectImport) (args, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	nodes, err := p.MetadataLayoutContext(ctx)
	if err != nil {
		return nil, err
	}
	return d.modelMetadata(ctx, nodes, nil)
}

// A nil root previews the source before conversion. Only placement fits geometry
// and creates reference entities, as siblings of the top-level objects.
func (d *Document) modelMetadata(ctx context.Context, nodes []db.ModelNode, root *entity) (args, error) {
	counts := map[string]int{}
	fitter := newBoundsFitter(d)
	roles := map[string]int{}
	index := refs.ReferenceIndex{}
	var links []entity
	references := 0
	var walk func([]db.ModelNode, *entity) error
	walk = func(nodes []db.ModelNode, parent *entity) error {
		for i, n := range nodes {
			if err := ctx.Err(); err != nil {
				return err
			}
			var e *entity
			if parent != nil {
				e = &parent.Children[i]
			}
			p, err := parseModelProperties(n.Properties)
			if err != nil {
				return fmt.Errorf("object %q: %w", n.Name, err)
			}
			if p.collision {
				if n.Key == "" && !hasModelMesh(n.Children) {
					return fmt.Errorf("object %q needs a mesh for autoBounds", n.Name)
				}
				if e != nil {
					components, err := fitter.autoBounds(e)
					if err != nil {
						return fmt.Errorf("object %q: %w", n.Name, err)
					}
					if err := d.editComponents(e, args{"components": components}); err != nil {
						return fmt.Errorf("object %q: %w", n.Name, err)
					}
				}
				counts["rigidbody"]++
			}
			if p.role != "" {
				references++
				target := engine.EntityId(fmt.Sprint(references))
				if e != nil {
					target = engine.EntityId(e.Id)
				}
				if err := index.Add(refs.StageReference{Role: p.role, Target: target, Many: p.many}); err != nil {
					return fmt.Errorf("object %q role %q: %w", n.Name, p.role, err)
				}
				roles[p.role]++
				if e != nil {
					ref, err := newEntity("reference")
					if err != nil {
						return err
					}
					ref.Name = n.Name + " link"
					f := ref.DataBinding[0].Fields
					f["Role"], f["Target"], f["Many"] = p.role, target, p.many
					links = append(links, ref)
				}
			}
			if err := walk(n.Children, e); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(nodes, root); err != nil {
		return nil, err
	}
	if len(links) > 0 {
		root.Children = append(root.Children, links...)
		// Check for role conflicts before committing the detached hierarchy.
		stage := d.Stage
		stage.Entities = append(slices.Clip(stage.Entities), *root)
		for _, issue := range project.CheckStageReferences(stage.ToMinimized()).Issues {
			if roles[issue.Role] > 0 {
				return nil, fmt.Errorf("role %q: %s", issue.Role, issue.Message)
			}
		}
	}
	return args{"components": counts, "roles": roles, "references": references}, nil
}

func hasModelMesh(nodes []db.ModelNode) bool {
	for _, n := range nodes {
		if n.Key != "" || hasModelMesh(n.Children) {
			return true
		}
	}
	return false
}
