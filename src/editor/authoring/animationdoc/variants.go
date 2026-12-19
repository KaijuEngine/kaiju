package animationdoc

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/engine/systems/animation"
)

// Variants holds named immutable snapshots. Copies share their data until
// the next gallery edit. Neither the gallery nor its history ships in .kanim.
type Variants struct {
	items      map[string]snapshot
	generation uint64
}

func (v Variants) Generation() uint64 { return v.generation }
func (v Variants) Names() []string    { return slices.Sorted(maps.Keys(v.items)) }
func (v Variants) Open(name string) (*Document, error) {
	s, ok := v.items[name]
	if !ok {
		return nil, fmt.Errorf("unknown animation variation %q", name)
	}
	return &Document{history: []snapshot{s}}, nil
}
func (v *Variants) Keep(name string, d *Document) error {
	if strings.TrimSpace(name) != name || name == "" || len(name) > 80 {
		return fmt.Errorf("enter a variation name of 1 to 80 bytes without surrounding spaces")
	}
	if _, ok := v.items[name]; ok {
		return fmt.Errorf("variation %q already exists", name)
	}
	size := len(d.Data())
	for _, s := range v.items {
		size += len(s.data)
	}
	if len(v.items) >= 16 || size > historyBytes {
		return fmt.Errorf("variation storage full, discard a variation first")
	}
	items := maps.Clone(v.items)
	if items == nil {
		items = make(map[string]snapshot)
	}
	items[name] = d.history[d.pos]
	v.items = items
	v.generation++
	return nil
}
func (v *Variants) Discard(name string) error {
	if _, ok := v.items[name]; !ok {
		return fmt.Errorf("unknown animation variation %q", name)
	}
	v.items = maps.Clone(v.items)
	delete(v.items, name)
	v.generation++
	return nil
}

// Accept replaces the clip or just the requested candidate channels. Use
// channel identity so a reordered variation cannot overwrite another track.
func (d *Document) Accept(candidate *Document, tracks []int) error {
	original := d.Clip()
	indexes := make(map[[4]string]int, len(original.Tracks))
	for i, t := range original.Tracks {
		indexes[channelID(t)] = i
	}
	next := candidate.Clip()
	if tracks != nil {
		if len(tracks) == 0 {
			return fmt.Errorf("select at least one variation track")
		}
		c := d.Plan().Clip()
		for _, i := range tracks {
			if i < 0 || i >= len(next.Tracks) {
				return fmt.Errorf("invalid variation track %d", i)
			}
			t := next.Tracks[i]
			id := channelID(t)
			if j, ok := indexes[id]; ok {
				c.Tracks[j] = t
			} else {
				c.Tracks = append(c.Tracks, t)
			}
		}
		next = c
	}
	p, err := animation.Compile(next)
	if err != nil {
		return err
	}
	if err := d.checkProtected(p.Clip()); err != nil {
		return err
	}
	states := make([]State, len(next.Tracks))
	for i, t := range next.Tracks {
		if j, ok := indexes[channelID(t)]; ok {
			states[i] = d.State(j)
		}
	}
	return d.commit(freeze(p, states))
}
