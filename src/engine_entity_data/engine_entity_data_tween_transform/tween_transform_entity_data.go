/******************************************************************************/
/* tween_transform_entity_data.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_tween_transform

import (
	"time"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/tweening"
	"kaijuengine.com/matrix"
)

var bindingKey = ""

type Easing int
type Repeat int

const (
	EasingLinear Easing = iota
	EasingIn
	EasingOut
	EasingInAndOut
	EasingInSine
	EasingOutSine
	EasingInAndOutSine
	EasingInQuad
	EasingOutQuad
	EasingInAndOutQuad
	EasingInCubic
	EasingOutCubic
	EasingInAndOutCubic
	EasingInQuart
	EasingOutQuart
	EasingInAndOutQuart
	EasingInQuint
	EasingOutQuint
	EasingInAndOutQuint
	EasingInExpo
	EasingOutExpo
	EasingInAndOutExpo
	EasingInCirc
	EasingOutCirc
	EasingInAndOutCirc
	EasingInBack
	EasingOutBack
	EasingInAndOutBack
	EasingInElastic
	EasingOutElastic
	EasingInAndOutElastic
	EasingInBounce
	EasingOutBounce
	EasingInAndOutBounce
)

const (
	RepeatNone Repeat = iota
	RepeatLoop
	RepeatPingPong
)

func init() {
	engine.RegisterEntityData(TweenTransformEntityData{})
}

func BindingKey() string {
	if bindingKey == "" {
		bindingKey = pod.QualifiedNameForLayout(TweenTransformEntityData{})
	}
	return bindingKey
}

type TweenTransformEntityData struct {
	Position    matrix.Vec3 `tip:"Set the target world position or the offset added to the starting world position."`
	Rotation    matrix.Vec3 `tip:"Set the target world rotation in degrees or the angles added to the starting rotation."`
	Scale       matrix.Vec3 `tip:"Set the target world scale or the amount added to each starting scale component."`
	Repeat      Repeat      `tip:"Play once, loop from the start or alternate forward and backward in ping-pong mode."`
	Easing      Easing      `tip:"Choose how progress changes over time, controlling acceleration and deceleration."`
	Time        float64     `tip:"Set the duration of one forward or backward pass in seconds."`
	Delay       float64     `tip:"Wait this many seconds before each pass, including repeats."`
	RepeatDelay float64     `tip:"Reserved for a separate repeat delay. Playback currently uses Delay before every pass."`
	RepeatCount int         `tip:"Set the total loops or ping-pong round trips. Zero or a negative value repeats indefinitely in repeat modes."`
	IsAbsolute  bool        `tip:"Use world targets directly. When off, add Position, Rotation and Scale to their starting world values."`
}

type tweenData struct {
	originalPosition matrix.Vec3
	originalRotation matrix.Vec3
	originalScale    matrix.Vec3
	targetPosition   matrix.Vec3
	targetRotation   matrix.Vec3
	targetScale      matrix.Vec3
	repeat           Repeat
	delay            float64
	repeatCount      int
	t                float32
	e                weak.Pointer[engine.Entity]
	isGoingTo        bool
}

func (d TweenTransformEntityData) Init(e *engine.Entity, host *engine.Host) {
	wp, wr, ws := e.Transform.WorldTransform()
	tween := tweenData{
		originalPosition: wp,
		originalRotation: wr,
		originalScale:    ws,
		targetPosition:   d.Position,
		targetRotation:   d.Rotation,
		targetScale:      d.Scale,
		repeat:           d.Repeat,
		repeatCount:      d.RepeatCount,
		delay:            d.RepeatDelay,
		e:                weak.Make(e),
		isGoingTo:        true,
	}
	if !d.IsAbsolute {
		tween.targetPosition.AddAssign(wp)
		tween.targetRotation.AddAssign(wr)
		tween.targetScale.AddAssign(ws)
	}
	tweenTo := func(float32) {
		se := tween.e.Value()
		if se == nil {
			return
		}
		p := matrix.Vec3Lerp(tween.originalPosition, tween.targetPosition, matrix.Float(tween.t))
		r := matrix.Vec3Lerp(tween.originalRotation, tween.targetRotation, matrix.Float(tween.t))
		s := matrix.Vec3Lerp(tween.originalScale, tween.targetScale, matrix.Float(tween.t))
		se.Transform.SetWorldPosition(p)
		se.Transform.SetWorldRotation(r)
		se.Transform.SetWorldScale(s)
	}
	var runTween func(to float32)
	tweenDone := func() {
		switch tween.repeat {
		case RepeatLoop:
			if tween.repeatCount > 0 {
				if tween.repeatCount == 1 {
					break
				}
				tween.repeatCount--
			}
			runTween(1)
		case RepeatPingPong:
			tween.isGoingTo = !tween.isGoingTo
			if tween.isGoingTo && tween.repeatCount > 0 {
				if tween.repeatCount == 1 {
					break
				}
				tween.repeatCount--
			}
			if tween.isGoingTo {
				runTween(1)
			} else {
				runTween(0)
			}
		}
	}
	wh := weak.Make(host)
	runTween = func(to float32) {
		h := wh.Value()
		if h == nil {
			return
		}
		run := func() {
			tween.t = 1 - to
			tweening.DoTweenExt(&tween.t, to, d.Time, tweening.Easing(d.Easing), tweenTo, tweenDone)
		}
		if d.Delay > 0 {
			h.RunAfterTime(time.Millisecond*(time.Duration(d.Delay*1000)), run)
		} else {
			h.RunNextFrame(run)
		}
	}
	runTween(1)
}
