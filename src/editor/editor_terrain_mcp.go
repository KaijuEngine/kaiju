package editor

import (
	"context"
	"errors"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_workspace"
	terrain "kaijuengine.com/editor/editor_workspace/mesh_terrain_workspace"
	mt "kaijuengine.com/editor/mesh_terrain"
)

func (l *liveAdapter) CheckTerrainDrop(ctx context.Context, path string) error {
	_, err := l.main(ctx, func() (any, error) {
		return nil, editor_workspace.CheckTerrainDrop(l.ed, path)
	})
	return err
}

// Runs on the editor thread. Validate the revision immediately before a
// commit, since an artist can keep working while a script evaluates.
func (l *liveAdapter) invokeTerrain(ctx context.Context, name string, args session.Args) (any, error) {
	w, ok := l.ed.currentWorkspace.(*terrain.Workspace)
	if !ok {
		return nil, errors.New("open the Terrain tab first")
	}
	switch name {
	case "terrain.current":
		return w.TerrainSnapshot()
	case "terrain.view":
		return w.TerrainView()
	case "terrain.pick":
		return w.PickTerrain(args)
	case "terrain.review":
		return w.TerrainProposal()
	case "terrain.trial":
		return w.TerrainTrial()
	case "terrain.inspector":
		return w.InspectTerrainTool(args)
	case "terrain.apply", "terrain.preview":
		current, err := w.TerrainSnapshot()
		if err != nil {
			return nil, err
		}
		draft, _ := args["draft"].(*mt.Session)
		if draft == nil || args["base"] != automation.TerrainRevision(current) {
			return nil, errors.New("Mesh Terrain changed while the script ran, inspect and retry")
		}
		if err = mcp.BeginCommit(ctx); err != nil {
			return nil, err
		}
		if name == "terrain.preview" {
			err = w.PreviewTerrain(draft)
		} else {
			err = w.ApplyTerrain(draft)
		}
		if err != nil {
			return nil, err
		}
		return session.Args{"revision": automation.TerrainRevision(draft), "preview": name == "terrain.preview"}, nil
	case "terrain.accept", "terrain.discard":
		proposal, err := w.TerrainProposal()
		if err != nil {
			return nil, err
		}
		if args["revision"] != automation.TerrainRevision(proposal) {
			return nil, errors.New("Mesh Terrain proposal changed, review it again")
		}
	}
	if err := mcp.BeginCommit(ctx); err != nil {
		return nil, err
	}
	var err error
	switch name {
	case "terrain.set_tool":
		input, ok := args["input"].(automation.TerrainToolInput)
		if !ok {
			return nil, errors.New("missing tool settings")
		}
		if err := w.SetTerrainTool(input); err != nil {
			return nil, err
		}
		return w.TerrainInspector(), nil
	case "terrain.tool_action":
		if err := w.TerrainToolCommand(args); err != nil {
			return nil, err
		}
		return w.TerrainInspector(), nil
	case "terrain.set_view":
		return w.SetTerrainView(args)
	case "terrain.show":
		path, _ := args["path"].(string)
		title, _ := args["name"].(string)
		err = w.ShowTerrain(path, title)
	case "terrain.accept":
		err = w.AcceptTerrain()
	case "terrain.discard":
		err = w.DiscardTerrain()
	default:
		return nil, errors.New("unknown Mesh Terrain command")
	}
	if err != nil {
		return nil, err
	}
	s, err := w.TerrainSnapshot()
	if err != nil {
		return nil, err
	}
	return session.Args{"revision": automation.TerrainRevision(s), "name": s.Doc.Name, "path": s.Path, "dirty": s.Dirty}, nil
}
