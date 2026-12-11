//go:build !android

package windowing

import (
	"encoding/binary"
	"golang.org/x/sys/unix"
	"strconv"
	"time"
)

// Linux joydev reports changes, including an initial state on opening a device.
type joystick struct {
	fd      int
	open    bool
	retry   time.Time
	buttons uint16
	axes    [8]int16
}

func (j *joystick) close() {
	if j.open {
		unix.Close(j.fd)
		j.open = false
	}
}
func (j *joystick) poll(w *Window, index int) {
	if !j.open {
		if time.Now().Before(j.retry) {
			return
		}
		fd, err := unix.Open("/dev/input/js"+strconv.Itoa(index), unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if err != nil {
			j.retry = time.Now().Add(time.Second)
			return
		}
		*j = joystick{fd: fd, open: true, axes: [8]int16{2: -32768, 5: -32768}}
	}
	var raw [8]byte
	for {
		n, err := unix.Read(j.fd, raw[:])
		if err == unix.EAGAIN {
			break
		}
		if err == unix.EINTR {
			continue
		}
		if err != nil || n != len(raw) {
			j.close()
			w.processGamepadStateEvent(&GamepadStateWindowEvent{gamepadId: uint8(index), connectionType: windowEventGamepadConnectionTypeDisconnected})
			return
		}
		value := int16(binary.NativeEndian.Uint16(raw[4:]))
		num := raw[7]
		switch raw[6] & 0x7f {
		case 1:
			if value == 0 {
				j.buttons &^= 1 << num
			} else {
				j.buttons |= 1 << num
			}
		case 2:
			if int(num) < len(j.axes) {
				j.axes[num] = value
			}
		}
	}
	state := j.state(uint8(index))
	w.processGamepadStateEvent(&state)
}
func (j *joystick) state(id uint8) GamepadStateWindowEvent {
	axis := func(v int16) int16 {
		if v > -7849 && v < 7849 {
			return 0
		}
		return max(v, -32767)
	}
	trigger := func(v int16) uint8 {
		t := uint8((int(v) + 32768) >> 8)
		if t < 30 {
			return 0
		}
		return t
	}
	a := j.axes
	b := j.buttons
	if a[6] < -16384 {
		b |= 1 << 14
	} else if a[6] > 16384 {
		b |= 1 << 15
	}
	if a[7] < -16384 {
		b |= 1 << 12
	} else if a[7] > 16384 {
		b |= 1 << 13
	}
	return GamepadStateWindowEvent{gamepadId: id, connectionType: windowEventGamepadConnectionTypeConnected, buttons: b, thumbLX: axis(a[0]), thumbLY: -axis(a[1]), thumbRX: axis(a[3]), thumbRY: -axis(a[4]), leftTrigger: trigger(a[2]), rightTrigger: trigger(a[5])}
}
