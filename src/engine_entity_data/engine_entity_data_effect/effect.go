package engine_entity_data_effect

import (
	"log/slog"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine_entity_data/content_id"
)

type EffectEntityData struct {
	Id content_id.Effect `visible:"false"`
}

func init()              { engine.RegisterEntityData(EffectEntityData{}) }
func BindingKey() string { return pod.QualifiedNameForLayout(EffectEntityData{}) }

func (d EffectEntityData) Init(e *engine.Entity, host *engine.Host) {
	p, err := effects.Load(host, string(d.Id))
	if err != nil {
		slog.Error("loading effect", "id", d.Id, "error", err)
		return
	}
	b, err := effects.New(host, p)
	if err != nil {
		slog.Error("creating effect", "id", d.Id, "error", err)
		return
	}
	b.Attach(e)
	e.OnDestroy.Add(b.Close)
	e.AddNamedData("Effect", b)
}
