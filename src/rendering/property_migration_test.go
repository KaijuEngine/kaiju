// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

// Shrink the record, swap the two floats, change color and boolean semantics,
// and add an initially inactive parameter at a new offset.
func migratedProgram(t *testing.T) *ShaderData {
	t.Helper()
	d := parameterShader(t)
	d.Properties = d.Properties[:5]
	d.Properties[0].ID, d.Properties[1].ID = "frost", "charge"
	d.Properties[0].Default[0] = 0.25
	d.Properties[1].Default[0] = 0.5
	d.Properties[2].Color = false
	d.Properties[3].Boolean = false
	d.Properties[4] = ShaderProperty{Parameter: true, ID: "fresh", Label: "Fresh", Type: "float", Location: 16, Default: []float64{0.9}}
	d.LayoutGroups[0].Layouts = d.LayoutGroups[0].Layouts[:4]
	var err error
	d.InstanceLayout, err = MaterialRecord(d.Properties)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestMaterialStructuralMigration(t *testing.T) {
	old := NewShader(parameterShader(t).Compile())
	draw := old.NewPropertyDrawInstance()
	before := draw.PropertyRevision()
	record := draw.DataPointer()
	m := matrix.Mat4Identity()
	m[12] = 3
	draw.SetModel(m)
	draw.Deactivate()
	charge, err := draw.FloatParameter("charge")
	if err != nil {
		t.Fatal(err)
	}
	speed, err := draw.Vec2Parameter("speed")
	if err != nil {
		t.Fatal(err)
	}
	if charge.Set(0.5) != nil || speed.Set(matrix.Vec2One()) != nil ||
		draw.SetBool("enabled", true) != nil || draw.SetColor("glow.tint", matrix.ColorRed()) != nil {
		t.Fatal("initial overrides")
	}
	draw.ClearDataChanged()
	data := migratedProgram(t)
	target := &Material{Id: "test", Shader: NewShader(data.Compile())}
	commit, dropped, err := preparePropertyMigration(draw, target)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dropped, []string{"glow.tint", "enabled", "speed"}) {
		t.Fatalf("dropped overrides %v", dropped)
	}
	if draw.DataPointer() != record || draw.PropertyRevision() != before || draw.DataChanged() || draw.source != old.properties {
		t.Fatal("preparation changed the live draw")
	}
	commit()
	if draw.PropertyRevision() <= before || !draw.DataChanged() || draw.IsInView() || draw.IsDestroyed() ||
		draw.Size() != int(data.InstanceLayout.Stride) || *(*gpuMat4)(draw.DataPointer()) != packMat4(m) {
		t.Fatal("lost draw state or old stride survived")
	}
	if !draw.PropertyOverridden("charge") || draw.PropertyOverridden("enabled") || draw.PropertyOverridden("glow.tint") {
		t.Fatal("incorrect override retention")
	}
	expectParameter(t, draw, "frost", float32(.25))
	expectParameter(t, draw, "fresh", float32(.9))
	expectParameter(t, draw, "enabled", uint32(0))
	expectParameter(t, draw, "glow.tint", matrix.Vec3Zero())
	if speed.Set(matrix.Vec2One()) == nil || charge.Set(.7) != nil {
		t.Fatal("stale parameter handle")
	}
	values := unsafe.Slice((*float32)(draw.DataPointer()), draw.Size()/4)
	if values[16] != .25 || values[17] != .7 {
		t.Fatalf("bad packed data: %v", values[16:])
	}
	after := draw.PropertyRevision()
	data.Properties[0].Default[0] = .8
	target.Shader.Reload(data.Compile())
	expectParameter(t, draw, "frost", float32(.8))
	if draw.PropertyRevision() <= after {
		t.Fatal("compatible updates after structural replacement must advance revision")
	}
}

func TestMaterialMigrationInheritance(t *testing.T) {
	for _, order := range []string{"parent-first", "child-first"} {
		t.Run(order, func(t *testing.T) {
			old := NewShader(parameterShader(t).Compile())
			root := old.NewPropertyDrawInstance()
			child := root.NewChild()
			other := root.NewChild()
			if root.SetFloat("charge", 1) != nil || child.SetFloat("charge", .75) != nil {
				t.Fatal("initial overrides")
			}
			target := &Material{Shader: NewShader(migratedProgram(t).Compile())}
			parentCommit, _, err := preparePropertyMigration(root, target)
			if err != nil {
				t.Fatal(err)
			}
			childCommit, _, err := preparePropertyMigration(child, target)
			if err != nil {
				t.Fatal(err)
			}
			if order == "child-first" {
				childCommit()
				expectParameter(t, child, "frost", float32(.25))
				expectParameter(t, root, "frost", float32(0))
				parentCommit()
			} else {
				parentCommit()
				expectParameter(t, child, "frost", float32(0))
				expectParameter(t, root, "frost", float32(.25))
				childCommit()
			}
			expectParameter(t, child, "charge", float32(.75))
			if child.ResetProperty("charge") != nil {
				t.Fatal("reset")
			}
			expectParameter(t, child, "charge", float32(1))
			if root.SetFloat("charge", .6) != nil {
				t.Fatal("update")
			}
			expectParameter(t, child, "charge", float32(.6))
			expectParameter(t, other, "charge", float32(.6))
			expectParameter(t, other, "frost", float32(0))
			if err := root.SetFloat("frost", .25); err != nil {
				t.Fatal(err)
			}
			expectParameter(t, other, "frost", float32(.25))
			if err := root.ResetProperty("frost"); err != nil {
				t.Fatal(err)
			}
			expectParameter(t, other, "frost", float32(0))
			if other.source != old.properties || other.Size() != int(old.data.InstanceLayout.Stride) {
				t.Fatal("unrelated draw was migrated")
			}
		})
	}
}

func TestMaterialMigrationAggregatesDroppedOverrides(t *testing.T) {
	old := &Material{Shader: NewShader(parameterShader(t).Compile())}
	next := &Material{Shader: NewShader(migratedProgram(t).Compile())}
	a, b := old.Shader.NewPropertyDrawInstance(), old.Shader.NewPropertyDrawInstance()
	if a.SetBool("enabled", true) != nil || b.SetBool("enabled", false) != nil || b.SetVec2("speed", matrix.Vec2One()) != nil {
		t.Fatal("initial overrides")
	}
	// Multiple registrations of one instance only require one migration.
	queue := &Drawings{backDraws: []Drawing{{Material: old, ShaderData: a}, {Material: old, ShaderData: b}, {Material: old, ShaderData: a}}}
	plan, err := queue.planReplacement(old, next)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.dropped) != 2 || plan.dropped["enabled"] != 2 || plan.dropped["speed"] != 1 {
		t.Fatalf("wrong dropped override counts %v", plan.dropped)
	}
	if a.source != old.Shader.properties || b.source != old.Shader.properties {
		t.Fatal("planning published the migration")
	}
}

func TestMaterialMigrationRejectsSharedRecord(t *testing.T) {
	for _, mode := range []string{"registered", "pending"} {
		t.Run(mode, func(t *testing.T) {
			old := &Material{Shader: NewShader(parameterShader(t).Compile()), renderPass: &RenderPass{}}
			next := &Material{Shader: NewShader(migratedProgram(t).Compile())}
			other := &Material{Shader: old.Shader, renderPass: &RenderPass{}}
			instance := old.Shader.NewPropertyDrawInstance()
			q := NewDrawings()
			draw := Drawing{Material: old, Mesh: &Mesh{}, ShaderData: instance}
			q.AddDrawing(draw)
			draw.Material = other
			q.AddDrawing(draw)
			if mode == "registered" {
				q.PreparePending(0)
			}
			if plan, err := q.planReplacement(old, next); err == nil || plan != nil {
				t.Fatal("migration would invalidate another material's instance stream")
			}
			if instance.source != old.Shader.properties {
				t.Fatal("failed migration changed the instance")
			}
		})
	}
}

func TestMaterialMigrationLateRegistration(t *testing.T) {
	mat := &Material{Shader: NewShader(parameterShader(t).Compile()), programConfig: &materialProgramConfig{}, renderPass: &RenderPass{}}
	mesh := &Mesh{}
	before := Drawing{Material: mat, Mesh: mesh, ShaderData: mat.Shader.NewPropertyDrawInstance()}
	mat.Shader = NewShader(migratedProgram(t).Compile())
	mat.pickingVariant = &Material{}
	current := mat.Shader.NewPropertyDrawInstance()
	after := Drawing{Material: mat, Mesh: mesh, ShaderData: current}
	q := NewDrawings()
	q.AddDrawing(before)
	q.AddDrawings([]Drawing{before, after, before})
	if build.Editor {
		oldPick, pick := current.PickingInstance(12)
		mat.pickingVariant = &Material{}
		after.bindPicking()
		q.AddDrawing(Drawing{Material: oldPick, Mesh: mesh, ShaderData: pick})
	}
	if len(q.backDraws) != 1 || q.backDraws[0].ShaderData != current {
		t.Fatal("stale record reached the queue or dislodged a valid draw")
	}
	if n := testing.AllocsPerRun(100, func() {
		q.backDraws = q.backDraws[:0]
		q.AddDrawing(after)
	}); n != 0 {
		t.Fatalf("registration of a current draw allocated %v times", n)
	}
}

func TestMaterialMigrationResponseOwnership(t *testing.T) {
	draw := NewShader(migratedProgram(t).Compile()).NewPropertyDrawInstance()
	data := responseShader(t)
	grow, _, err := preparePropertyMigration(draw, &Material{Shader: NewShader(data.Compile())})
	if err != nil {
		t.Fatal(err)
	}
	grow()
	if err := draw.SetFloat("charge", .6); err != nil {
		t.Fatal(err)
	}
	h, err := draw.Response("power")
	if err != nil || h.Set(50) != nil {
		t.Fatal("bind response", err)
	}
	smaller := migratedProgram(t)
	smaller.Responses = data.Responses[:1]
	smaller.Responses[0].Tracks = smaller.Responses[0].Tracks[:1]
	commit, _, err := preparePropertyMigration(draw, &Material{Shader: NewShader(smaller.Compile())})
	if err != nil {
		t.Fatal(err)
	}
	commit()
	if err := h.Set(25); err != nil {
		t.Fatal(err)
	}
	expectParameter(t, draw, "charge", float32(1))
	if err := h.Reset(); err != nil {
		t.Fatal(err)
	}
	expectParameter(t, draw, "charge", float32(.6))
}

func TestMaterialMigrationPreservesRig(t *testing.T) {
	data := ShaderData{Name: "material/skin"}
	if err := ReflectShader(&data, map[string][]byte{"Vertex": stockStage(t, "basic_skinned.vert"), "Fragment": stockStage(t, "basic.frag")}); err != nil {
		t.Fatal(err)
	}
	draw := NewShader(data.Compile()).NewPropertyDrawInstance()
	header := draw.SkinningHeader()
	header.CreateBones([]int32{17})
	header.jointTransforms[0][12] = 3
	record := slices.Clone(draw.record)
	before := draw.PropertyRevision()
	for _, target := range []*Material{nil, {}, {Shader: NewShader(parameterShader(t).Compile())}} {
		if commit, _, err := preparePropertyMigration(draw, target); commit != nil || err == nil {
			t.Fatal("accepted missing shader or incompatible skeleton")
		}
	}
	if draw.PropertyRevision() != before || !slices.Equal(draw.record, record) {
		t.Fatal("failed reload changed the draw")
	}
	commit, _, err := preparePropertyMigration(draw, &Material{Shader: NewShader(data.Compile())})
	if err != nil {
		t.Fatal(err)
	}
	commit()
	if draw.SkinningHeader() != header || header.FindBone(17) == nil || header.jointTransforms[0][12] != 3 {
		t.Fatal("lost rig or pose")
	}
}
