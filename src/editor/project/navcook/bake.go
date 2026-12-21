package navcook

import (
	"context"

	"kaijuengine.com/engine/stages"
	nav "kaijuengine.com/engine/systems/navigation"
)

// Bake is shared by authoring, validation and packaging. A Stage without
// navigation components has no navigation product.
func Bake(ctx context.Context, s stages.Stage, read func(string) ([]byte, error), previous *nav.Mesh) (*Input, *nav.Mesh, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	in, err := Extract(s, read)
	if err != nil || in == nil {
		return nil, nil, err
	}
	mesh, err := (nav.TerrainBaker{}).Bake(ctx, in.Source, in.Profiles, previous)
	if err != nil {
		return nil, nil, err
	}
	if err = in.ValidateMesh(mesh); err != nil {
		return nil, nil, err
	}
	return in, mesh, ctx.Err()
}
