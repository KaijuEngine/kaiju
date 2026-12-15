package materialstudio

import (
	"reflect"
	"strconv"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func checkGraph(t *testing.T, d *m.Document, scope string) *Graph {
	t.Helper()
	g, err := OpenGraph(d, scope)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGraphPinCheckingAndOutputs(t *testing.T) {
	d := m.StockPBR()
	g := checkGraph(t, &d, "")
	if g.Types["baseColor"] != m.Color || g.Types["coverage"] != m.Float {
		t.Fatal(g.Types)
	}
	if got := g.InputTypes(GraphOutput, 0); !reflect.DeepEqual(got, []m.Type{m.Color}) {
		t.Fatalf("incorrect suggested input types %v", got)
	}
	for _, id := range g.Order {
		for pin := range g.Pins[id] {
			for _, typ := range g.InputTypes(id, pin) {
				if !g.Accepts(id, pin, typ) {
					t.Fatalf("%s rejected suggested type %s", id, typ)
				}
			}
		}
	}
	for _, bad := range []struct {
		src, dst string
		pin      int
	}{
		{"baseColor", "meshTint", 1}, // cycle
		{"baseMap", "coverage", 0},   // incompatible overload
		{"absent", "meshTint", 0}, {"baseMap", GraphOutput, 0}, {"coverage", GraphOutput, -1},
	} {
		if err := g.Connect(bad.src, bad.dst, bad.pin); err == nil {
			t.Error("accepted", bad)
		}
	}
	if _, err := m.Compile(d); err != nil {
		t.Fatal(err)
	}
	id, err := g.Add(m.Node{Op: "surface"}, "baseColor")
	if err != nil {
		t.Fatal(err)
	}
	g = checkGraph(t, &d, "")
	if g.Nodes[id].Args[0] != "baseColor" {
		t.Fatal(g.Nodes[id])
	}
	if err = g.Connect("coverage", id, 1); err != nil {
		t.Fatal(err)
	}
	if err = g.Connect(id, GraphOutput, 2); err != nil {
		t.Fatal(err)
	}
	if d.Outputs["surface"] != id || len(d.Outputs) != 1 {
		t.Fatal(d.Outputs)
	}
	if _, err = m.Compile(d); err != nil {
		t.Fatal(err)
	}
	if err = g.Connect("baseColor", GraphOutput, 0); err != nil {
		t.Fatal(err)
	}
	if d.Outputs["color"] != "baseColor" || len(d.Outputs) != 1 {
		t.Fatal(d.Outputs)
	}
	if err = g.Connect("", GraphOutput, 0); err != nil || len(d.Outputs) != 0 {
		t.Fatal(err, d.Outputs)
	}
}

func TestGraphExtractFunctionWithExternalInputs(t *testing.T) {
	d := m.StockUnlit()
	g := checkGraph(t, &d, "")
	id, err := g.Collapse(map[string]bool{"meshTint": true, "baseColor": true})
	if err != nil {
		t.Fatal(err)
	}
	if id != "baseColor" || d.Outputs["color"] != id || len(d.Functions) != 1 || len(d.Functions[0].Inputs) != 3 {
		t.Fatal(d)
	}
	if _, err = m.Compile(d); err != nil {
		t.Fatal(err)
	}
	nested := checkGraph(t, &d, d.Functions[0].ID)
	if _, err = nested.Add(m.Node{Op: "call", Ref: d.Functions[0].ID}, ""); err == nil {
		t.Fatal("accepted recursion")
	}
	if err = nested.Connect("meshTint", GraphOutput, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Compile(d); err != nil {
		t.Fatal(err)
	}
	g = checkGraph(t, &d, "")
	if _, err = g.Collapse(map[string]bool{"meshA": true, "meshRGB": true}); err == nil {
		t.Fatal("two results accepted")
	}
}

func TestGraphCopyPasteAndDeletion(t *testing.T) {
	d := m.New("Graph", m.DomainUnlit)
	d.Nodes = []m.Node{m.Constant("red", m.Color, 1, 0, 0), m.Apply("invert", "one_minus", "red")}
	d.Outputs["color"] = "invert"
	g := checkGraph(t, &d, "")
	c := g.Copy(map[string]bool{"red": true, "invert": true})
	ids, err := g.Paste(c, matrix.Vec2{30, 60})
	if err != nil {
		t.Fatal(err)
	}
	g = checkGraph(t, &d, "")
	if len(ids) != 2 || g.Nodes[ids[1]].Args[0] != ids[0] || g.Nodes[ids[1]].Position[0] != 30 {
		t.Fatal(ids, d)
	}
	g.Nodes[ids[0]].Value[0] = 0
	if c[0].Value[0] != 1 || g.Nodes["red"].Value[0] != 1 {
		t.Fatal("clipboard aliases a mutable literal")
	}
	g.Delete(map[string]bool{"invert": true})
	if d.Outputs["color"] != "red" {
		t.Fatal("did not reconnect unary node")
	}
	if _, err = m.Compile(d); err != nil {
		t.Fatal(err)
	}
}

func TestGraphExtractRejectsDisconnectedIslands(t *testing.T) {
	d := m.New("Test", m.DomainUnlit)
	d.Nodes = []m.Node{
		m.Constant("a", m.Color, 1, 0, 0),
		m.Apply("b", "one_minus", "a"),
		m.Apply("c", "one_minus", "b"),
	}
	d.Outputs["color"] = "b"
	g := checkGraph(t, &d, "")
	if _, err := g.Collapse(map[string]bool{"a": true, "c": true}); err == nil {
		t.Fatal("function would feed its result back through b")
	}
	if _, err := m.Compile(d); err != nil {
		t.Fatalf("failed edit mutated source: %v", err)
	}
}

func TestGraphLayoutDeterministicOnDraft(t *testing.T) {
	d := m.StockPBR()
	d.Nodes = append(d.Nodes, m.Apply("a", "mul", "b", "a"), m.Apply("b", "x", "a"))
	Arrange(&d)
	before, _ := m.Encode(d)
	Arrange(&d)
	after, _ := m.Encode(d)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("nondeterministic layout")
	}
	g := checkGraph(t, &d, "")
	if g.Nodes["tint"].Position[0] >= g.Nodes["baseColor"].Position[0] {
		t.Error("operand must precede consumer")
	}
	if _, err := OpenGraph(&d, "broken"); err == nil {
		t.Error("missing function opened")
	}
}

func BenchmarkGraphIndex(b *testing.B) {
	d := m.New("large", m.DomainUnlit)
	for i := range 1500 {
		d.Nodes = append(d.Nodes, m.Constant(strconv.Itoa(i), m.Float, 1))
	}
	for b.Loop() {
		if _, err := OpenGraph(&d, ""); err != nil {
			b.Fatal(err)
		}
	}
}
