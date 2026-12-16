# Procedural animation

Use `host.Animate` to play a sequence of local transform changes. The host advances it in simulation seconds during the animation phase, before gameplay. Pausing the host or deactivating the target stops its clock. A fixed simulation step advances the same animation. Start, pause, resume and cancel players on the host thread.

```go
package example

import (
    "kaijuengine.com/engine"
    "kaijuengine.com/engine/systems/tweening"
    "kaijuengine.com/matrix"
)

func ShowTreasure(host *engine.Host, door, gem *engine.Entity) *engine.MotionPlayer {
    destination := door.Transform.Position().Add(matrix.Vec3{0, -3, 0})
    return host.Animate(door,
        engine.Shake(.05, .18),
        engine.MoveTo(destination, .65).Ease(tweening.EasingOutCubic),
    ).OnComplete(func() {
        host.Animate(gem, engine.Bob(.15, 1.5)).Loop()
        host.Animate(gem, engine.Pulse(1.1, 1)).Loop()
    })
}
```

Each step starts from the previous step's final pose. Excess time carries into the next step. Use `Delay(seconds)` for a gap. `MoveTo` and `ScaleTo` accept local targets. `RotateTo` interpolates local Euler degrees, including full turns. `LookAt(point, seconds)` turns local +Z toward a point in parent space. `Shake` displaces the object in XY and `Bob` moves it along Y. Both return to the original position. `Pulse` takes a scale multiplier at the peak. Pass an authored `tweening.TransformClip` to `engine.ClipMotion` for one validated forward pass at the clip's speed.

Call `Pause`, `Resume` or `Cancel` on the returned player. Cancel leaves the current pose in place. Completion fires once after the last step, including when a single frame crosses multiple steps. Cancellation and destruction suppress completion. `Loop` repeats from the initial values of the channels used by the sequence. An all-instant sequence runs once. Avoid two writers on one channel, including an autoplay timeline or a dynamic physics body. Animate a visual child when gameplay owns its parent's position.
