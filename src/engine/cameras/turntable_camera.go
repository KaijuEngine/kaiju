/******************************************************************************/
/* turntable_camera.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package cameras

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

type TurntableCamera struct {
	StandardCamera
	pitch matrix.Float
	yaw   matrix.Float
	zoom  matrix.Float
}

// ToTurntable converts a standard camera to a turntable camera.
func ToTurntable(camera *StandardCamera) *TurntableCamera {
	defer tracing.NewRegion("cameras.ToTurntable").End()
	tc := &TurntableCamera{
		StandardCamera: *camera,
		yaw:            0.0,
		pitch:          0.0,
	}
	tc.updateView = tc.internalUpdateView
	tc.updateProjection = tc.internalUpdateProjection
	// The copied camera must not rewrite its source's projection cache.
	tc.csmSplits = nil
	tc.csmProjections = nil
	tc.csmDirty = true
	return tc
}

// Yaw returns the yaw of the camera.
func (c *TurntableCamera) Yaw() matrix.Float { return c.yaw }

// Pitch returns the pitch of the camera.
func (c *TurntableCamera) Pitch() matrix.Float { return c.pitch }

// Zoom returns the zoom of the camera.
func (c *TurntableCamera) Zoom() matrix.Float { return c.zoom }

// SetPosition sets the position of the camera.
func (c *TurntableCamera) SetPosition(position matrix.Vec3) {
	defer tracing.NewRegion("TurntableCamera.SetPosition").End()
	c.position = position
	c.zoom = position.Z()
	c.updateViewAndPosition()
}

// SetPositionAndLookAt fits the orbit to both world points. The embedded
// StandardCamera setter alone would rebuild the view from stale orbit angles.
func (c *TurntableCamera) SetPositionAndLookAt(position, lookAt matrix.Vec3) {
	offset := position.Subtract(lookAt)
	horizontal := matrix.Sqrt(offset.X()*offset.X() + offset.Z()*offset.Z())
	if horizontal > matrix.FloatEpsilon {
		c.yaw = matrix.Atan2(offset.X(), offset.Z())
	}
	c.pitch = matrix.Atan2(-offset.Y(), horizontal)
	c.zoom = offset.Length()
	c.lookAt = lookAt
	c.position = position
	c.callUpdateView()
}

// SetLookAt sets the look at position of the camera.
func (c *TurntableCamera) SetLookAt(lookAt matrix.Vec3) {
	defer tracing.NewRegion("TurntableCamera.SetLookAt").End()
	c.lookAt = lookAt
	c.updateViewAndPosition()
}

// SetLookAtWithUp sets the look at position of the camera and the up vector to use.
func (c *TurntableCamera) SetLookAtWithUp(point, up matrix.Vec3) {
	defer tracing.NewRegion("TurntableCamera.SetLookAtWithUp").End()
	c.lookAt = point
	c.up = up
	c.updateViewAndPosition()
}

// Pan pans the camera while keeping the same facing by the given delta.
func (c *TurntableCamera) Pan(delta matrix.Vec3) {
	defer tracing.NewRegion("TurntableCamera.Pan").End()
	d := delta.Scale(c.zoom)
	u := c.Up()
	u.ScaleAssign(-d.Y())
	r := c.Right()
	r.ScaleAssign(-d.X())
	c.lookAt.AddAssign(u)
	c.lookAt.AddAssign(r)
	c.updateViewAndPosition()
}

// Dolly moves the camera closer/further from the look at point by the given delta.
func (c *TurntableCamera) Dolly(delta matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.Dolly").End()
	zoom := c.zoom
	diff := c.position.Subtract(c.lookAt)
	length := diff.Length()
	zoom += delta * length
	if c.position.Z() <= 0.0 {
		zoom += 0.001
	}
	c.SetZoom(zoom)
}

// DollyTo scales the camera's distance from targetPoint by 1 + delta while
// keeping the target at the same screen position.
func (c *TurntableCamera) DollyTo(delta matrix.Float, targetPoint matrix.Vec3) {
	defer tracing.NewRegion("TurntableCamera.DollyTo").End()
	c.lookAt.AddAssign(c.lookAt.Subtract(targetPoint).Scale(delta))
	c.SetZoom(c.zoom * (1 + delta))
}

// Orbit orbits the camera around the look at point by the given delta.
func (c *TurntableCamera) Orbit(delta matrix.Vec3) {
	defer tracing.NewRegion("TurntableCamera.Orbit").End()
	if delta.Equals(matrix.Vec3Zero()) {
		return
	}
	c.pitch += delta.X()
	c.yaw += delta.Y()
	c.updateViewAndPosition()
}

func (c *TurntableCamera) FlyRotate(yawDelta, pitchDelta matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.FlyRotate").End()
	c.yaw += matrix.Deg2Rad(yawDelta)
	c.pitch += matrix.Deg2Rad(pitchDelta)
	const maxPitch = 89.0 * matrix.DegToRadVal
	const minPitch = -89.0 * matrix.DegToRadVal
	if c.pitch > maxPitch {
		c.pitch = maxPitch
	}
	if c.pitch < minPitch {
		c.pitch = minPitch
	}
	c.FlyUpdateView()
}

func (c *TurntableCamera) FlyUpdateView() {
	defer tracing.NewRegion("TurntableCamera.FlyUpdateView").End()
	direction := matrix.Vec3{
		-matrix.Sin(c.yaw) * matrix.Cos(c.pitch),
		matrix.Sin(c.pitch),
		-matrix.Cos(c.yaw) * matrix.Cos(c.pitch),
	}
	direction.Normalize()
	c.lookAt = c.position.Add(direction.Scale(c.zoom))
	c.view = matrix.Mat4LookAt(c.position, c.lookAt, c.up)
	c.iView = c.view
	c.iView.Inverse()
	c.updateFrustum()
	c.markChanged()
}

// SetYaw sets the yaw of the camera.
func (c *TurntableCamera) SetYaw(yaw matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.SetYaw").End()
	c.setYaw(yaw)
	c.updateViewAndPosition()
}

// SetPitch sets the pitch of the camera.
func (c *TurntableCamera) SetPitch(pitch matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.SetPitch").End()
	c.setPitch(pitch)
	c.updateViewAndPosition()
}

// SetZoom sets the zoom of the camera.
func (c *TurntableCamera) SetZoom(zoom matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.SetZoom").End()
	c.setZoom(zoom)
	c.updateViewAndPosition()
}

// SetYawAndPitch sets the yaw and pitch of the camera. This helps skip
// needless view matrix calculations by setting both before updating the view.
func (c *TurntableCamera) SetYawAndPitch(yaw, pitch matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.SetYawAndPitch").End()
	c.setYaw(yaw)
	c.setPitch(pitch)
	c.updateViewAndPosition()
}

// SetYawPitchZoom sets the yaw, pitch, and zoom of the camera. This helps skip
// needless view matrix calculations by setting all three before updating the view.
func (c *TurntableCamera) SetYawPitchZoom(yaw, pitch, zoom matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.SetYawPitchZoom").End()
	c.setYaw(yaw)
	c.setPitch(pitch)
	c.setZoom(zoom)
	c.updateViewAndPosition()
}

// RayCast will project a ray from the camera's position given a screen position
// using the camera's view and projection matrices.
func (c *TurntableCamera) RayCast(cursorPosition matrix.Vec2) geometry.Ray {
	defer tracing.NewRegion("TurntableCamera.RayCast").End()
	return c.internalRayCast(cursorPosition, c.iView.ExtractPosition())
}

func (c *TurntableCamera) internalUpdateView() {
	defer tracing.NewRegion("TurntableCamera.internalUpdateView").End()
	c.view = matrix.Mat4Identity()
	tx := c.lookAt.X()
	ty := c.lookAt.Y()
	tz := c.lookAt.Z()
	rx := c.pitch
	ry := c.yaw
	rz := matrix.Float(0.0)
	di := c.zoom
	a := rx * 0.5
	b := ry * 0.5
	cc := rz * 0.5
	d := matrix.Cos(a)
	e := matrix.Sin(a)
	f := matrix.Cos(b)
	g := matrix.Sin(b)
	h := matrix.Cos(cc)
	i := matrix.Sin(cc)
	j := f*e*h + g*d*i
	k := f*-e*i + g*d*h
	l := f*d*i - g*e*h
	m := f*d*h - g*-e*i
	n := j * j
	o := k * k
	p := l * l
	q := m * m
	r := j * k
	s := k * l
	t := j * l
	u := m * j
	v := m * k
	w := m * l
	x := q + n - o - p
	y := (r + w) * 2.0
	z := (t - v) * 2.0
	A := (r - w) * 2.0
	B := q - n + o - p
	C := (s + u) * 2.0
	D := (t + v) * 2.0
	E := (s - u) * 2.0
	F := q - n - o + p
	G := di
	H := -(tx + D*G)
	I := -(ty + E*G)
	J := -(tz + F*G)
	c.view[0] = x
	c.view[1] = A
	c.view[2] = D
	c.view[3] = 0.0
	c.view[4] = y
	c.view[5] = B
	c.view[6] = E
	c.view[7] = 0.0
	c.view[8] = z
	c.view[9] = C
	c.view[10] = F
	c.view[11] = 0.0
	c.view[12] = x*H + y*I + z*J
	c.view[13] = A*H + B*I + C*J
	c.view[14] = D*H + E*I + F*J
	c.view[15] = 1.0
	c.iView = c.view
	c.iView.Inverse()
	c.updateFrustum()
}

func (c *TurntableCamera) updateViewAndPosition() {
	defer tracing.NewRegion("TurntableCamera.updateViewAndPosition").End()
	c.position.SetZ(c.zoom)
	c.callUpdateView()
	c.position = c.iView.ExtractPosition()
}

func (c *TurntableCamera) setYaw(yaw matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.setYaw").End()
	c.yaw = matrix.Deg2Rad(yaw)
	direction := matrix.Vec3{
		matrix.Cos(c.yaw) * matrix.Cos(c.pitch),
		matrix.Sin(c.pitch),
		matrix.Sin(c.yaw) * matrix.Cos(c.pitch),
	}
	direction.Normalize()
	c.lookAt = c.position.Add(direction)
}

func (c *TurntableCamera) setPitch(pitch matrix.Float) {
	defer tracing.NewRegion("TurntableCamera.setPitch").End()
	c.pitch = matrix.Deg2Rad(pitch)
	direction := matrix.Vec3{
		matrix.Cos(c.yaw) * matrix.Cos(c.pitch),
		matrix.Sin(c.pitch),
		matrix.Sin(c.yaw) * matrix.Cos(c.pitch),
	}
	direction.Normalize()
	c.lookAt = c.position.Add(direction)
}

func (c *TurntableCamera) setZoom(zoom matrix.Float) {
	c.zoom = zoom
}
