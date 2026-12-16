/******************************************************************************/
/* actions_test.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func testMap(t *testing.T, actions ...Action) *ActionMap {
	t.Helper()
	m, err := NewActionMap(actions)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestActionConfigRoundTrip(t *testing.T) {
	cfg, err := ParseActionConfig([]byte(`[
 {"name":"menu","repeatDelay":0.3,"repeatInterval":0.1,"bindings":[{"key":" Space "},{"button":"BOTTOM"}]},
 {"name":"aim","bindings":[{"device":3,"axis":"right_x","scale":-1,"deadzone":0.25}]}
 ]`))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	round, err := ParseActionConfig(data)
	if err != nil || !reflect.DeepEqual(round, cfg) {
		t.Fatalf("round trip %s: %+v %v", data, round, err)
	}
	m := testMap(t, round...)
	if !slices.Equal(m.Names(), []string{"aim", "menu"}) {
		t.Fatalf("names: %v", m.Names())
	}
	if m.State("missing") != (ActionState{}) {
		t.Fatal("unknown action must be inactive")
	}
}

func TestActionValidation(t *testing.T) {
	for _, bad := range []string{
		"", "null", "{}", "[] []", "[] junk", "[{}]",
		`[{"name":"x","bindings":[]}]`,
		`[{"name":" x","bindings":[{"key":"F1"}]}]`,
		`[{"name":"x","bindings":[{"key":"A"}]},{"name":"x","bindings":[{"key":"B"}]}]`,
		`[{"name":"x","bindings":[{"key":"A","gain":2}]}]`,
		`[{"name":"x","bindings":[{"key":"A"}],"repeat":1}]`,
		`[{"name":"x","bindings":[{"key":"Esc"},{"key":"escape"}]}]`,
		`[{"name":"x","bindings":[{"key":"A"}],"repeatDelay":0.2}]`,
		`[{"name":"x","bindings":[{"key":"A"}],"repeatInterval":-1}]`,
	} {
		if _, err := ParseActionConfig([]byte(bad)); err == nil {
			t.Errorf("accepted invalid input: %s", bad)
		}
	}
	for _, b := range []Binding{
		{}, {Key: "bad"}, {Button: "bad"}, {Axis: "bad"},
		{Key: "C", Button: "left"}, {Key: "W", Device: 1}, {Button: "left", Device: -1}, {Axis: "left_x", Device: GamepadMaxDevices},
		{Button: "top", Deadzone: .4}, {Axis: "left_y", Deadzone: 1}, {Axis: "left_y", Deadzone: -.1},
		{Key: "W", Scale: matrix.Inf(1)}, {Axis: "left_y", Deadzone: matrix.NaN()},
	} {
		if _, err := NewActionMap(ActionConfig{{Name: "test", Bindings: []Binding{b}}}); err == nil {
			t.Errorf("accepted invalid binding: %+v", b)
		}
	}
}

func TestActionNameCoverage(t *testing.T) {
	seen := map[int]bool{}
	for _, name := range KeyboardNames() {
		key, ok := LookupKey(name)
		if !ok || key < 0 || key >= KeyboardKeyMaximum {
			t.Errorf("bad key %q", name)
		}
		seen[key] = true
	}
	if len(seen) != KeyboardKeyMaximum {
		t.Errorf("resolved %d of %d keys", len(seen), KeyboardKeyMaximum)
	}
	if len(ButtonNames()) != int(GamepadButtonMax) || len(AxisNames()) != GamepadAxisMax {
		t.Fatal("incomplete gamepad names")
	}
	for _, name := range ButtonNames() {
		if b, ok := LookupGamepadButton(name); !ok || b >= GamepadButtonMax {
			t.Errorf("bad button %q", name)
		}
	}
	for _, name := range AxisNames() {
		if a, ok := LookupGamepadAxis(name); !ok || a < 0 || a >= GamepadAxisMax {
			t.Errorf("bad axis %q", name)
		}
	}
}

func TestActionTapsAndRemap(t *testing.T) {
	k, p := NewKeyboard(), NewGamepad()
	p.Connected(0)
	cfg := ActionConfig{{Name: "jump", Bindings: []Binding{{Key: "Space"}, {Button: "bottom"}}}}
	m := testMap(t, cfg...)
	cfg[0].Bindings[0].Key = "A"
	for _, tap := range []func(){
		func() { k.SetKeyDownUp(KeyboardKeySpace) },
		func() { k.SetKeyDown(KeyboardKeySpace); k.SetKeyUp(KeyboardKeySpace) },
		func() {
			p.SetButtonDown(0, GamepadButtonActionBottom)
			p.SetButtonUp(0, GamepadButtonActionBottom)
			if !p.IsButtonUp(0, GamepadButtonActionBottom) {
				t.Fatal("gamepad lost release")
			}
		},
	} {
		tap()
		m.Update(&k, &p, 1.0/60)
		if m.State("jump") != (ActionState{Pressed: true, Released: true}) {
			t.Fatalf("tap %+v", m.State("jump"))
		}
		k.EndUpdate()
		p.EndUpdate()
		m.Update(&k, &p, 1.0/60)
		if m.State("jump") != (ActionState{}) {
			t.Fatalf("stale tap %+v", m.State("jump"))
		}
	}
	k.SetKeyDown(KeyboardKeySpace)
	m.Update(&k, nil, 0)
	if !m.Pressed("jump") || !m.Held("jump") || m.Value("jump") != 1 {
		t.Fatal("first press")
	}
	if err := m.Configure(ActionConfig{{Name: "jump"}}); err == nil || !m.Held("jump") {
		t.Fatal("failed remap changed live bindings")
	}
	if err := m.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	k.EndUpdate()
	m.Update(&k, nil, 0)
	if m.Held("jump") {
		t.Fatal("old key active after remap")
	}
	k.SetKeyDown(KeyboardKeyA)
	m.Update(&k, nil, 0)
	if !m.Pressed("jump") {
		t.Fatal("new key inactive after remap")
	}
	if err := m.Configure(ActionConfig{}); err != nil || len(m.Names()) != 0 {
		t.Fatal("clearing bindings failed")
	}
}

func TestActionCombinedInput(t *testing.T) {
	k, p := NewKeyboard(), NewGamepad()
	m := testMap(t, Action{Name: "jump", Bindings: []Binding{{Key: "A"}, {Button: "bottom", Device: 1}}})
	p.Connected(0)
	p.Connected(1)
	p.SetButtonDown(0, GamepadButtonActionBottom)
	m.Update(&k, &p, 0)
	if m.Held("jump") {
		t.Fatal("wrong controller")
	}
	k.SetKeyDown(KeyboardKeyA)
	m.Update(&k, &p, 0)
	k.EndUpdate()
	p.SetButtonDown(1, GamepadButtonActionBottom)
	m.Update(&k, &p, 0)
	p.EndUpdate()
	if m.Pressed("jump") || m.Value("jump") != 1 {
		t.Fatal("second binding retriggered action")
	}
	k.SetKeyUp(KeyboardKeyA)
	m.Update(&k, &p, 0)
	if m.Released("jump") || !m.Held("jump") {
		t.Fatal("one binding is still active")
	}
	p.Disconnected(1)
	m.Update(&k, &p, 0)
	if !m.Released("jump") {
		t.Fatal("device disconnected while held")
	}
	p.Connected(1)
	m.Update(&k, &p, 0)
	if m.Held("jump") {
		t.Fatal("old button state after reconnect")
	}
}

func TestAxisMapping(t *testing.T) {
	k, p := NewKeyboard(), NewGamepad()
	p.Connected(0)
	m := testMap(t, Action{Name: "move", Bindings: []Binding{{Key: "A", Scale: -1}, {Key: "D"}, {Axis: "left_x", Scale: -1, Deadzone: .25}}})
	for _, tc := range []struct {
		input float32
		want  matrix.Float
	}{{0, 0}, {-.25, 0}, {.625, -.5}, {-1, 1}, {1.001, -1}} {
		p.SetAxis(0, GamepadAxisLeftHorizontal, tc.input)
		m.Update(&k, &p, 0)
		if v := m.Value("move"); v != tc.want {
			t.Errorf("input %v got %v, want %v", tc.input, v, tc.want)
		}
	}
	k.SetKeyDown(KeyboardKeyD)
	m.Update(&k, &p, 0)
	if m.Value("move") != 0 || !m.Released("move") {
		t.Fatal("digital and analog did not cancel")
	}
	p.Reset()
	k.SetKeyDown(KeyboardKeyA)
	m.Update(&k, &p, 0)
	if m.Held("move") {
		t.Fatal("opposing keys did not cancel")
	}
}

func TestActionRepeat(t *testing.T) {
	for _, rate := range []int{30, 60, 240} {
		k := NewKeyboard()
		m := testMap(t, Action{Name: "next", Bindings: []Binding{{Key: "Right"}}, RepeatDelay: .3, RepeatInterval: .1})
		k.SetKeyDown(KeyboardKeyRight)
		m.Update(&k, nil, 1.0/float64(rate))
		k.EndUpdate()
		if !m.Pressed("next") || m.Repeated("next") {
			t.Fatal("initial repeat")
		}
		for i := 1; i <= 10*rate; i++ {
			m.Update(&k, nil, 1.0/float64(rate))
			want := i >= rate*3/10 && i%(rate/10) == 0
			if m.Repeated("next") != want || m.Pressed("next") {
				t.Fatalf("rate %d tick %d: %+v", rate, i, m.State("next"))
			}
		}
		m.Update(&k, nil, .35)
		if got := m.State("next").Repeats; got != 3 {
			t.Fatalf("long frame produced %d repeats", got)
		}
		k.SetKeyUp(KeyboardKeyRight)
		m.Update(&k, nil, 1)
		if m.Repeated("next") || !m.Released("next") {
			t.Fatal("release repeated")
		}
	}
}
