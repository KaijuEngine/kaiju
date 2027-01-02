package gameplay

import ()

type Preview struct {
	Name          string
	Width, Height int
}

func (p *Preview) WindowGeometry() (int, int, int, int) { return p.Width, p.Height, 0, 0 }
func (p *Preview) AutomaticWindowScaling() bool         { return false }
func (p *Preview) WindowTitle() string                  { return p.Name }
