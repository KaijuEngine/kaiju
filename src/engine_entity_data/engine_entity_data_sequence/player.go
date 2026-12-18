package engine_entity_data_sequence

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/systems/sequence"
	audio "kaijuengine.com/engine_entity_data/engine_entity_data_audio"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
)

// Player runs on the host simulation thread before gameplay and physics.
type Player struct {
	OnEvent          events.EventWithArg[sequence.Cue]
	program          *sequence.Program
	owner            *engine.Entity
	host             *engine.Host
	targets          map[string]*engine.Entity
	bindings         map[address]*binding
	elapsed, current float64
	playing, started bool
	err              error
	count            uint64
	last             sequence.Cue
}

func SequenceFor(e *engine.Entity) *Player   { return unique[Player](e, sequence.BindingKey) }
func (p *Player) Name() string               { return p.program.Root.Name }
func (p *Player) Mode() string               { return p.program.Root.Mode }
func (p *Player) Duration() float64          { return p.program.Root.Duration }
func (p *Player) Speed() float64             { return p.program.Root.Speed }
func (p *Player) Time() float64              { return p.current }
func (p *Player) Playing() bool              { return p.playing }
func (p *Player) Err() error                 { return p.err }
func (p *Player) EventCount() uint64         { return p.count }
func (p *Player) LastEvent() sequence.Cue    { return p.last }
func (p *Player) Samples() []sequence.Sample { return p.program.Sample(p.current) }

func startSequence(raw string, e *engine.Entity, h *engine.Host) {
	d, err := sequence.Decode(raw)
	if err != nil {
		slog.Error("Invalid sequence", "entity", e.Name(), "error", err)
		return
	}
	if SequenceFor(e) != nil {
		slog.Error("Multiple sequences on one controller", "entity", e.Name())
		return
	}
	program, err := d.Compile()
	if err != nil {
		return
	}
	p := &Player{program: program, owner: e, host: h}
	e.AddNamedData(sequence.BindingKey, p)
	cancel := h.AddAnimationUpdate(p.update)
	e.OnDestroy.Add(func() { cancel(); p.Pause(); p.owner = nil; p.OnEvent.Clear() })
	if d.Autoplay {
		_ = p.Play()
	}
}

const claimPrefix = "kaiju.sequence.owner."

func (p *Player) Pause() {
	p.playing = false
	for k, b := range p.bindings {
		b.entity.RemoveNamedData(claimPrefix+k.property, p)
	}
	p.targets = nil
	p.bindings = nil
}

func (p *Player) stop(err error) error {
	p.Pause()
	p.err = err
	if err != nil {
		slog.Error("Sequence paused", "sequence", p.Name(), "error", err)
	}
	return err
}

func (p *Player) resolve() error {
	if p.owner == nil || p.owner.IsDestroyed() {
		return errors.New("sequence controller destroyed")
	}
	p.err = nil
	p.targets = map[string]*engine.Entity{"": p.owner}
	p.bindings = map[address]*binding{}
	for _, t := range p.program.Tracks {
		e := p.targets[t.Target]
		if e == nil {
			e = p.host.EntityById(engine.EntityId(t.Target))
			if e == nil || e.IsDestroyed() {
				return fmt.Errorf("missing target %q", t.Target)
			}
			p.targets[t.Target] = e
		}
		if sequence.IsEvent(t.Property) {
			continue
		}
		key := address{t.Target, t.Property}
		b, err := bind(p.host, e, t)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", e.Name(), t.Property, err)
		}
		if p.bindings[key] != nil {
			continue
		}
		claim := claimPrefix + t.Property
		if len(e.NamedData(claim)) != 0 {
			return fmt.Errorf("%s.%s is already animated", e.Name(), t.Property)
		}
		e.AddNamedData(claim, p)
		if b.read != nil {
			b.last = b.read()
		}
		p.bindings[key] = b
	}
	return nil
}

// Play resumes a pause. A new play or replay emits the initial cues once.
// Seeking to zero is silent, including the subsequent resume.
func (p *Player) Play() error {
	if p.playing {
		return nil
	}
	if err := p.resolve(); err != nil {
		return p.stop(err)
	}
	if p.current == p.Duration() && p.Mode() != "pingpong" {
		p.elapsed, p.current, p.started = 0, 0, false
	}
	if err := p.apply(); err != nil {
		return p.stop(err)
	}
	p.playing = true
	if !p.started {
		p.started = true
		return p.emit(p.program.InitialEvents())
	}
	return nil
}

// Seek pauses at an exact clip time, without sending events or playing
// sounds. Replay of a ping-pong clip resumes on its forward leg.
func (p *Player) Seek(t float64) error {
	if !(t >= 0 && t <= p.Duration()) {
		return errors.New("seek time outside sequence duration")
	}
	p.Pause()
	if err := p.resolve(); err != nil {
		return p.stop(err)
	}
	p.current, p.elapsed, p.started = t, t, true
	return p.stop(p.apply())
}

func (p *Player) update(dt float64) {
	if !p.playing || !p.owner.IsActive() || dt <= 0 {
		return
	}
	next := p.elapsed + dt*p.Speed()
	cues, err := p.program.Events(p.elapsed, next)
	if err != nil {
		p.stop(err)
		return
	}
	p.elapsed, p.current = next, p.program.PlaybackTime(next)
	if err := p.apply(); err != nil {
		p.stop(err)
		return
	}
	if err := p.emit(cues); err != nil {
		return
	}
	if p.Mode() == "once" && p.current >= p.Duration() {
		p.Pause()
	}
}

func (p *Player) emit(cues []sequence.Cue) error {
	for _, cue := range cues {
		if !p.playing {
			break
		}
		e := p.targets[cue.Target]
		if e == nil || e.IsDestroyed() {
			return p.stop(fmt.Errorf("missing event target %q", cue.Target))
		}
		if cue.Property == "audio.play" && !audio.Trigger(e, cue.Value.(string)) {
			return p.stop(fmt.Errorf("missing audio trigger %q on %q", cue.Value, e.Name()))
		}
		p.count++
		p.last = cue
		p.OnEvent.Execute(cue)
	}
	return nil
}

// Check every target before writing. Gameplay owns the last word each
// simulation step. If it wrote a bound property, stop instead of fighting it.
func (p *Player) apply() error {
	for id, e := range p.targets {
		if e.IsDestroyed() || id != "" && p.host.EntityById(engine.EntityId(id)) != e {
			return fmt.Errorf("lost entity %q", id)
		}
	}
	for k, b := range p.bindings {
		if b.check != nil && !b.check() {
			return fmt.Errorf("lost binding %q on %q", k.property, k.target)
		}
		if b.last != nil && b.read() != b.last {
			return fmt.Errorf("gameplay changed %q on %q", k.property, k.target)
		}
	}
	// Commit all sprite channels together. The renderer can then compare
	// against its previous pose, and a rejected region never becomes live.
	pending := map[*engine.Entity]*sprite.SpriteRendererEntityData{}
	for _, s := range p.Samples() {
		b := p.bindings[address{s.Target, s.Property}]
		if b.sprite != nil {
			next := pending[b.entity]
			if next == nil {
				copy := *b.sprite
				next = &copy
				pending[b.entity] = next
			}
			_, field := sequence.Field(s.Property)
			if err := sequence.Assign(reflect.ValueOf(next).Elem().FieldByName(field), s.Value); err != nil {
				return err
			}
			continue
		}
		if err := b.write(s.Value); err != nil {
			return fmt.Errorf("%s on %q: %w", s.Property, s.Target, err)
		}
		if b.read != nil {
			b.last = b.read()
		}
	}
	for e, next := range pending {
		if *next == *sprite.RuntimeFor(e) {
			continue
		}
		if err := next.Refresh(e, p.host); err != nil {
			return fmt.Errorf("refreshing sprite %q: %w", e.Name(), err)
		}
	}
	if len(pending) > 0 {
		for _, b := range p.bindings {
			if b.sprite != nil {
				b.last = b.read()
			}
		}
	}
	for _, e := range p.targets {
		syncPose(e)
	}
	return nil
}
