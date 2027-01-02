package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

type Spring struct{ Rate matrix.Float }

func (s *Spring) Start(c engine.Context)                   {}
func (s *Spring) Update(c engine.Context, dt matrix.Float) {}
