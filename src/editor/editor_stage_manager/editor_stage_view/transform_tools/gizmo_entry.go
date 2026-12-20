package transform_tools

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// Only arithmetic on decimal literals is allowed. The expression is short
// and evaluated from the original drag state, never the previous preview.
func gizmoNumber(text string, kind ToolState) (matrix.Float, bool) {
	if text == "" || len(text) > 48 {
		return 0, false
	}
	multiplier := matrix.Float(1)
	if kind == ToolStateMove {
		switch {
		case strings.HasSuffix(text, "cm"):
			multiplier = .01
			text = strings.TrimSuffix(text, "cm")
		case strings.HasSuffix(text, "mm"):
			multiplier = .001
			text = strings.TrimSuffix(text, "mm")
		default:
			text = strings.TrimSuffix(text, "m")
		}
	}
	if kind == ToolStateScale && (strings.HasPrefix(text, "*") || strings.HasPrefix(text, "/")) {
		text = "1" + text
	}
	if strings.Contains(text, "//") || strings.Contains(text, "/*") {
		return 0, false
	}
	expr, err := parser.ParseExpr(text)
	if err != nil {
		return 0, false
	}
	n, ok := evalGizmoNumber(expr)
	n *= multiplier
	return n, ok && matrix.Abs(n) <= 1e7 && (kind != ToolStateScale || n >= .001)
}

func evalGizmoNumber(expr ast.Expr) (matrix.Float, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.INT && e.Kind != token.FLOAT {
			return 0, false
		}
		v, err := strconv.ParseFloat(e.Value, matrix.FloatBits)
		return matrix.Float(v), err == nil
	case *ast.ParenExpr:
		return evalGizmoNumber(e.X)
	case *ast.UnaryExpr:
		v, ok := evalGizmoNumber(e.X)
		if e.Op == token.SUB {
			return -v, ok
		}
		return v, ok && e.Op == token.ADD
	case *ast.BinaryExpr:
		x, xok := evalGizmoNumber(e.X)
		y, yok := evalGizmoNumber(e.Y)
		if !xok || !yok {
			return 0, false
		}
		switch e.Op {
		case token.ADD:
			return x + y, true
		case token.SUB:
			return x - y, true
		case token.MUL:
			return x * y, true
		case token.QUO:
			if y != 0 {
				return x / y, true
			}
		}
	}
	return 0, false
}

func (d *gizmoDrag) keyPress(p hid.KeyPress) {
	key := p.Key
	if key == hid.KeyboardKeyBackspace {
		if len(d.entry) > 0 {
			d.entry = d.entry[:len(d.entry)-1]
		}
		return
	}
	if key == hid.KeyboardKeyDelete {
		d.entry = ""
		return
	}
	if len(d.entry) >= 48 || p.Alt {
		return
	}
	switch {
	case key >= hid.KeyboardKey0 && key <= hid.KeyboardKey9:
		if p.Shift {
			switch key {
			case hid.KeyboardKey0:
				d.entry += ")"
			case hid.KeyboardKey8:
				d.entry += "*"
			case hid.KeyboardKey9:
				d.entry += "("
			}
		} else {
			d.entry += string(rune('0' + key - hid.KeyboardKey0))
		}
	case key >= hid.KeyboardNumKey0 && key <= hid.KeyboardNumKey9:
		d.entry += string(rune('0' + key - hid.KeyboardNumKey0))
	case key == hid.KeyboardKeyPeriod || key == hid.KeyboardNumKeyPeriod:
		d.entry += "."
	case key == hid.KeyboardNumKeyAdd || (key == hid.KeyboardKeyEqual && p.Shift):
		d.entry += "+"
	case key == hid.KeyboardKeyMinus || key == hid.KeyboardNumKeySubtract:
		d.entry += "-"
	case key == hid.KeyboardKeyForwardSlash || key == hid.KeyboardNumKeyDivide:
		d.entry += "/"
	case key == hid.KeyboardNumKeyMultiply:
		d.entry += "*"
	case key == hid.KeyboardKeyC && len(d.entry) > 0:
		d.entry += "c"
	case key == hid.KeyboardKeyM && len(d.entry) > 0:
		d.entry += "m"
	}
}
