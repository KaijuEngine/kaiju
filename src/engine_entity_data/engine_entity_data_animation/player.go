package engine_entity_data_animation

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/animation"
)

// Player belongs to the host thread. Pausing retains channel ownership.
// Stopping or completing releases it. A stopped player's pose can be held
// without blocking subsequent playback by another player.
type Player struct {
	owner                           *engine.Entity
	life                            *lifetime
	attachment                      *engine.ComponentRef[AnimationPlayer]
	config                          AnimationPlayer
	clips                           map[string]*boundClip
	active                          *boundClip
	cancel                          func()
	elapsed, current, carry         float64
	playing, acquired, startPending bool
	generation                      uint64
	lastError                       error
}

func PlayerFor(e *engine.Entity) *Player {
	if e != nil {
		for _, v := range e.NamedData(PlayerBindingKey()) {
			if p, ok := v.(*Player); ok {
				return p
			}
		}
	}
	return nil
}

// NewPlayer binds all clips before exposing the player. Plans are immutable
// and may be shared by multiple instances. Self is implicit. If Default is
// empty here the lexically first alias wins (Stage uses hierarchy order).
func NewPlayer(h *engine.Host, owner *engine.Entity, config AnimationPlayer, plans map[string]*animation.Plan, targets map[string]*engine.Entity) (*Player, error) {
	if h == nil || owner == nil || owner.IsDestroyed() || PlayerFor(owner) != nil {
		return nil, errors.New("animation needs a live owner without another player")
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	resolved := map[string]*engine.Entity{"": owner}
	for slot, e := range targets {
		if !validName(slot) || animation.NormalizeTarget(slot) == "" || e == nil || e.IsDestroyed() {
			return nil, fmt.Errorf("invalid animation target %q", slot)
		}
		resolved[slot] = e
	}
	p := &Player{owner: owner, life: lifetimeOf(owner), config: config, clips: make(map[string]*boundClip)}
	for _, name := range slices.Sorted(maps.Keys(plans)) {
		plan := plans[name]
		if !validName(name) || plan == nil {
			return nil, fmt.Errorf("invalid animation clip %q", name)
		}
		clip, err := bindClip(h, resolved, name, plan)
		if err != nil {
			return nil, fmt.Errorf("animation %q: %w", name, err)
		}
		p.clips[name] = clip
		if p.config.Default == "" {
			p.config.Default = name
		}
	}
	p.active = p.clips[p.config.Default]
	if p.active == nil {
		return nil, fmt.Errorf("missing default animation %q", p.config.Default)
	}
	if config.StartTime > p.Duration() {
		return nil, errors.New("animation start exceeds default duration")
	}
	p.current, p.elapsed = config.StartTime, config.StartTime
	p.startPending = config.StartTime == 0
	if config.Autoplay {
		if err := p.start(p.active, p.current, true, p.startPending); err != nil {
			return nil, err
		}
	}
	owner.AddNamedData(PlayerBindingKey(), p)
	p.cancel = h.AddAnimationUpdate(p.update)
	return p, nil
}

func (p *Player) Name() string      { return p.active.name }
func (p *Player) Duration() float64 { return p.active.duration }
func (p *Player) Time() float64     { return p.current }
func (p *Player) Progress() float64 { return p.current / p.Duration() }
func (p *Player) Playing() bool     { return p.playing }
func (p *Player) Mode() string      { return p.config.Mode }
func (p *Player) Speed() float64    { return p.config.Speed }
func (p *Player) Err() error        { return p.lastError }
func (p *Player) Names() []string   { return slices.Sorted(maps.Keys(p.clips)) }

func (p *Player) SetSpeed(rate float64) error {
	c := p.config
	c.Speed = rate
	if err := c.Validate(); err != nil {
		return err
	}
	p.config = c
	return nil
}

// Check all channels before interrupting the previous clip. A failed switch
// (e.g. an occupied channel) leaves the previous playback intact.
func (p *Player) acquire(next *boundClip) error {
	if !p.live() {
		return errors.New("animation player closed")
	}
	for _, ch := range next.channels {
		if other := ch.owners[ch.key]; other != nil && other != p {
			return fmt.Errorf("%q already owns %s.%s on %q", other.Name(), ch.key.property, ch.key.axis, ch.entity.Name())
		}
		if _, ok := ch.binding.Read(); !ok {
			return fmt.Errorf("lost %s on %q", ch.key.property, ch.entity.Name())
		}
	}
	if p.acquired && p.active == next {
		return nil
	}
	p.release(p.config.RestoreOnStop)
	p.active = next
	for i := range next.channels {
		ch := &next.channels[i]
		ch.restore, _ = ch.binding.Read()
		ch.owners[ch.key] = p
	}
	p.acquired = true
	return nil
}

func (p *Player) release(restore bool) {
	p.generation++
	p.playing = false
	if !p.acquired {
		return
	}
	for _, ch := range p.active.channels {
		if restore {
			ch.binding.Write(ch.restore)
		}
		delete(ch.owners, ch.key)
	}
	p.acquired = false
}

func (p *Player) start(clip *boundClip, time float64, play, initial bool) error {
	if err := p.acquire(clip); err != nil {
		return err
	}
	p.generation++
	p.current, p.elapsed, p.carry = time, time, 0
	p.playing, p.startPending = play, initial
	p.lastError = clip.apply(time)
	if p.lastError != nil {
		p.release(p.config.RestoreOnStop)
	}
	return p.lastError
}

// Play starts a named clip from zero. An empty name selects Default.
// Gameplay callbacks, including time-zero cues, wait for a simulation tick.
func (p *Player) Play(name string) error {
	if name == "" {
		name = p.config.Default
	}
	clip := p.clips[name]
	if clip == nil {
		return fmt.Errorf("unknown animation %q", name)
	}
	return p.start(clip, 0, true, true)
}

func (p *Player) Pause() { p.playing = false; p.generation++ }

func (p *Player) live() bool {
	if p.owner == nil || p.life.dead || p.owner.IsDestroyed() {
		return false
	}
	if p.attachment != nil {
		_, ok := p.attachment.Get()
		return ok
	}
	return true
}

func (p *Player) Resume() error {
	if p.playing {
		return nil
	}
	if p.config.Mode == "once" && p.current == p.Duration() {
		return p.Play(p.Name())
	}
	elapsed, carry := p.elapsed, p.carry
	err := p.start(p.active, p.current, true, p.startPending)
	p.elapsed, p.carry = elapsed, carry // retain the return leg of ping-pong
	return err
}

// Seek samples an exact time without firing cues. The player is paused at
// the requested pose. Seeking onto a cue does not arm it on resume.
func (p *Player) Seek(time float64) error {
	if !(time >= 0 && time <= p.Duration()) {
		return errors.New("seek outside animation duration")
	}
	return p.start(p.active, time, false, false)
}

func (p *Player) SetProgress(u float64) error {
	if !(u >= 0 && u <= 1) {
		return errors.New("progress must be in [0,1]")
	}
	return p.Seek(u * p.Duration())
}

func (p *Player) Stop() {
	p.release(p.config.RestoreOnStop)
	p.elapsed, p.current, p.carry, p.startPending = 0, 0, 0, true
}

func (p *Player) Close() {
	if p.owner == nil {
		return
	}
	p.Stop()
	p.cancel()
	if !p.life.dead {
		p.owner.RemoveNamedData(PlayerBindingKey(), p)
	}
	p.owner = nil
}

func (p *Player) update(dt float64) {
	if !p.live() {
		p.Close()
		return
	}
	if !p.playing || !p.owner.IsActive() || dt <= 0 {
		return
	}
	b := p.active
	// Carry lost low bits into the next step. In particular, summing 30
	// ordinary 60 Hz updates naively falls just short of a cue at 0.5 s.
	step := dt*p.config.Speed + p.carry
	end := p.elapsed + step
	carry := step - (end - p.elapsed)
	if p.config.Mode == "once" {
		end = min(end, b.duration)
	}
	// A cue may interrupt its own clip, remove the component, or destroy
	// the hierarchy. Never write the old clip's pose over the replacement.
	generation := p.generation
	var failure error
	visit := func(i int, elapsed float64) {
		if failure != nil || p.generation != generation || !p.live() {
			return
		}
		cue := b.cues[i]
		p.current, p.elapsed, p.carry = cue.time, elapsed, 0
		if failure = b.apply(cue.time); failure != nil {
			return
		}
		if cue.target.IsDestroyed() || !cue.invoke() {
			failure = fmt.Errorf("lost target for cue %d", i)
		}
	}
	if p.startPending {
		p.startPending = false
		b.plan.StartCues(func(i int) { visit(i, 0) })
		if p.generation != generation {
			return
		}
	}
	if err := b.plan.VisitCrossings(p.elapsed, end, p.config.Mode, visit); err != nil {
		failure = err
	}
	if p.generation != generation {
		return
	}
	if !p.live() {
		p.Close()
		return
	}
	if failure == nil {
		p.elapsed, p.carry = end, carry
		p.current = b.plan.PlaybackTime(end, p.config.Mode)
		failure = b.apply(p.current)
	}
	if failure != nil {
		p.lastError = failure
		p.Stop()
		slog.Error("Animation playback stopped", "clip", b.name, "error", failure)
	} else if p.config.Mode == "once" && end == b.duration {
		p.release(p.config.RestoreOnFinish)
	}
}
