package authoring

import "kaijuengine.com/engine/systems/visual2d"

// TileRegionChange describes the consequences of reslicing a sheet. The tile's
// pivot and metadata stay independent of the source region's properties.
type TileRegionChange struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Region  string `json:"region"`
	Removed bool   `json:"removed"` // the referenced region would be removed
}

func tileChanges(d visual2d.SpriteDocument, next []visual2d.Region) []TileRegionChange {
	if len(d.Tiles) == 0 {
		return nil
	}
	before := make(map[string]visual2d.Frame, len(d.Regions))
	after := make(map[string]visual2d.Frame, len(next))
	for _, r := range d.Regions {
		before[r.ID] = r.Frame
	}
	for _, r := range next {
		after[r.ID] = r.Frame
	}
	var changes []TileRegionChange
	for _, t := range d.Tiles {
		old := before[t.Region]
		incoming, ok := after[t.Region]
		if !ok || incoming.Source != old.Source || incoming.Trim != old.Trim || incoming.Size != old.Size {
			changes = append(changes, TileRegionChange{ID: t.ID, Name: t.Name, Region: t.Region, Removed: !ok})
		}
	}
	return changes
}
