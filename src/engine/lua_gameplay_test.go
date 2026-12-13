package engine

import (
	"testing"

	"kaijuengine.com/lua"
	"kaijuengine.com/matrix"
)

func TestLuaGameplayIsolation(t *testing.T) {
	h := NewHost("scripts", nil, nil)
	a, b := h.NewEntity(), h.NewEntity()
	h.SetEntityId(a, "a")
	h.SetEntityId(b, "b")
	a.SetName("First")
	b.SetName("Second")
	first, second := Context{h, a}, Context{h, b}
	const source = `
		assert(_G.count == nil and math.modified == nil and loadfile == nil and os == nil)
		count, math.modified = 0, true
		local ticks = 0
		return {
			start = function(self)
				assert(self.entity:name() == self.label and self.entity:id() == self.id)
				assert(self.enabled and self.color[4] == 1 and self.scalar == 9007199254740993)
				assert(self.entity:find("missing") == nil)
				self.other = self.entity:find(self.target)
				self.entity:setPosition(table.unpack(self.offset))
			end,
			update = function(self, dt)
				count, ticks = count+1, ticks+1
				self.entity:translate(self.speed*dt, ticks, count)
			end,
			fixedUpdate = function(self, dt)
				self.entity:rotate(0, dt*360, 0)
			end,
			lateUpdate = function(self, dt)
				local x, y, z = self.entity:position()
				self.entity:setScale(x, y, z)
			end,
			destroy = function(self)
				self.other:setRotation(0, 0, 90)
			end
		}`
	var one, two LuaBehaviour
	defer one.Destroy(first)
	defer two.Destroy(second)
	start := func(instance *LuaBehaviour, ctx Context, target EntityId, speed matrix.Float) {
		instance.Start(ctx, source, "move.component.lua", map[string]any{
			"id": ctx.Entity.Id(), "label": ctx.Entity.Name(), "target": target, "speed": speed,
			"enabled": true, "color": matrix.ColorWhite(), "offset": matrix.Vec3{1, 2, 3},
			"scalar": uint64(9007199254740993),
		})
		if instance.vm == nil {
			t.Fatal("script failed to start")
		}
	}
	start(&one, first, "b", 4)
	start(&two, second, "a", 8)
	if one.vm != two.vm || one.vm.users != 2 {
		t.Fatal("attachments must share the host's arena")
	}
	one.Update(first, .25)
	one.Update(first, .25)
	one.FixedUpdate(first, .25)
	two.Update(second, .25)
	two.LateUpdate(second, .25)
	if a.Transform.Position() != (matrix.Vec3{3, 5, 6}) || a.Transform.Rotation()[1] != 90 ||
		b.Transform.Scale() != (matrix.Vec3{3, 3, 4}) {
		t.Fatalf("unexpected transforms: %v %v %v", a.Transform.Position(), a.Transform.Rotation(), b.Transform.Scale())
	}
	one.Destroy(first)
	if b.Transform.Rotation()[2] != 90 || two.vm.users != 1 {
		t.Fatal("destroy callback or shared VM release failed")
	}
	// Reuse freed registry slots and run GC while another script is still live.
	start(&one, first, "b", 4)
	lua.GC(two.vm.state, lua.LUA_GCCOLLECT)
	two.Update(second, .25)
	if b.Transform.Position() != (matrix.Vec3{5, 5, 6}) {
		t.Fatal("second script stopped after first was removed")
	}
	one.Destroy(first)
	two.Destroy(second)
	if h.components.gameplay.state != nil || h.components.gameplay.users != 0 {
		t.Fatal("last attachment leaked the VM")
	}
}

func TestLuaGameplayFailureCleanup(t *testing.T) {
	h := NewHost("scripts", nil, nil)
	ctx := Context{h, h.NewEntity()}
	var a, b LuaBehaviour
	defer a.Destroy(ctx)
	defer b.Destroy(ctx)
	a.Start(ctx, `return {
		update=function(self) self.entity:translate(1,0,0); error("failed") end,
		fixedUpdate=function(self) self.entity:rotate(0, 20, 0) end,
		lateUpdate=function(self) self.entity:setPosition(0/0, 2, 3) end,
		destroy=function(self) error("cleanup") end
	}`, "bad-hook.component.lua", nil)
	if a.vm == nil {
		t.Fatal("load failed")
	}
	for _, source := range []string{
		"broken", "error('top-level')", "return nil", "return {start=function() end, update=true}",
		"return {start=function(self) error('start') end}",
	} {
		b.Start(ctx, source, "bad.component.lua", nil)
		if b.vm != nil || a.vm.users != 1 || lua.GetTop(a.vm.state) != 2 {
			t.Fatalf("invalid script retained a handle or changed the stack: %s", source)
		}
	}
	for range 2 {
		a.Update(ctx, .5)
		a.FixedUpdate(ctx, .5)
		a.LateUpdate(ctx, .5)
	}
	if ctx.Entity.Transform.Position() != (matrix.Vec3{1, 0, 0}) ||
		ctx.Entity.Transform.Rotation()[1] != 40 || lua.GetTop(a.vm.state) != 2 {
		t.Fatal("failure affected other phases, ran more than once, or leaked stack values")
	}
	a.Destroy(ctx)
	if h.components.gameplay.state != nil || h.components.gameplay.users != 0 {
		t.Fatal("destroy failure leaked the VM")
	}
}
