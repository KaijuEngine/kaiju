// LuaPort: Phase 6 test helpers (luatest build)
//
// Go ports of the ltests.c buildop/printcode listing and the luac.c
// PrintCode/PrintHeader/PrintDebug formatters, used to diff the Go compiler
// output against the C luac -l -l goldens.

package lua

import (
	"fmt"
	"strings"
)

// luacPrintProto formats a Proto exactly like luac.c -l -l, with the source
// normalized to "<name>" and pointers normalized to a fixed token so goldens
// are stable across machines.
func luacPrintProto(f *Proto, sourceName string) string {
	var b strings.Builder
	printHeader(&b, f, sourceName)
	printCode(&b, f)
	printDebug(&b, f)
	for i := 0; i < f.Sizep; i++ {
		b.WriteString(luacPrintProto(protoP(f)[i], sourceName))
	}
	return b.String()
}

func printHeader(b *strings.Builder, f *Proto, sourceName string) {
	s := sourceName
	if len(s) > 0 && (s[0] == '@' || s[0] == '=') {
		s = s[1:]
	}
	fmt.Fprintf(b, "\n%s <%s:%d,%d> (%d instructions at 0x0)\n",
		map[bool]string{true: "main", false: "function"}[f.Linedefined == 0],
		s, f.Linedefined, f.Lastlinedefined, f.Sizecode)
	fmt.Fprintf(b, "%d%s param%s, %d slot%s, %d upvalue%s, %d local%s, %d constant%s, %d function%s\n",
		int(f.Numparams), plusSuffix(isvararg(f)), pluralSuffix(int(f.Numparams)),
		int(f.Maxstacksize), pluralSuffix(int(f.Maxstacksize)), int(f.Sizeupvalues), pluralSuffix(f.Sizeupvalues),
		f.Sizelocvars, pluralSuffix(f.Sizelocvars), f.Sizek, pluralSuffix(f.Sizek),
		f.Sizep, pluralSuffix(f.Sizep))
}

func printCode(b *strings.Builder, f *Proto) {
	code := protoCode(f)
	for pc := 0; pc < f.Sizecode; pc++ {
		i := code[pc]
		o := GET_OPCODE(i)
		a := GETARG_A(i)
		bb := GETARG_B(i)
		c := GETARG_C(i)
		ax := GETARG_Ax(i)
		bx := GETARG_Bx(i)
		sb := GETARG_sB(i)
		sc := GETARG_sC(i)
		vb := GETARG_vB(i)
		vc := GETARG_vC(i)
		sbx := GETARG_sBx(i)
		isk := GETARG_k(i)
		line := luaG_getfuncline(f, pc)
		fmt.Fprintf(b, "\t%d\t", pc+1)
		if line > 0 {
			fmt.Fprintf(b, "[%d]\t", line)
		} else {
			fmt.Fprintf(b, "[-]\t")
		}
		fmt.Fprintf(b, "%-9s\t", opnames[o])
		switch o {
		case OP_MOVE, OP_LOADI, OP_LOADF:
			if o == OP_LOADI || o == OP_LOADF {
				fmt.Fprintf(b, "%d %d", a, sbx)
			} else {
				fmt.Fprintf(b, "%d %d", a, bb)
			}
		case OP_LOADK:
			fmt.Fprintf(b, "%d %d", a, bx)
			fmt.Fprintf(b, "\t; ")
			printConstant(b, f, bx)
		case OP_LOADKX:
			fmt.Fprintf(b, "%d", a)
			fmt.Fprintf(b, "\t; ")
			printConstant(b, f, GETARG_Ax(code[pc+1]))
		case OP_LOADFALSE, OP_LFALSESKIP, OP_LOADTRUE, OP_VARARGPREP:
			fmt.Fprintf(b, "%d", a)
		case OP_LOADNIL:
			fmt.Fprintf(b, "%d %d", a, bb)
			fmt.Fprintf(b, "\t; %d out", bb+1)
		case OP_GETUPVAL, OP_SETUPVAL:
			fmt.Fprintf(b, "%d %d", a, bb)
			fmt.Fprintf(b, "\t; %s", upvalName(f, bb))
		case OP_GETTABUP:
			fmt.Fprintf(b, "%d %d %d", a, bb, c)
			fmt.Fprintf(b, "\t; %s ", upvalName(f, bb))
			printConstant(b, f, c)
		case OP_GETTABLE, OP_GETI, OP_GETVARG:
			fmt.Fprintf(b, "%d %d %d", a, bb, c)
		case OP_GETFIELD:
			fmt.Fprintf(b, "%d %d %d", a, bb, c)
			fmt.Fprintf(b, "\t; ")
			printConstant(b, f, c)
		case OP_SETTABUP:
			fmt.Fprintf(b, "%d %d %d%s", a, bb, c, iskStr(isk))
			fmt.Fprintf(b, "\t; %s ", upvalName(f, a))
			printConstant(b, f, bb)
			if isk != 0 {
				fmt.Fprintf(b, " ")
				printConstant(b, f, c)
			}
		case OP_SETTABLE, OP_SETI, OP_SETFIELD:
			fmt.Fprintf(b, "%d %d %d%s", a, bb, c, iskStr(isk))
			if isk != 0 {
				fmt.Fprintf(b, "\t; ")
				if o == OP_SETFIELD {
					printConstant(b, f, bb)
					fmt.Fprintf(b, " ")
				}
				printConstant(b, f, c)
			}
		case OP_NEWTABLE:
			fmt.Fprintf(b, "%d %d %d%s", a, vb, vc, iskStr(isk))
			fmt.Fprintf(b, "\t; %d", vc+GETARG_Ax(code[pc+1])*(MAXARG_C+1))
		case OP_SELF:
			fmt.Fprintf(b, "%d %d %d%s", a, bb, c, iskStr(isk))
			if isk != 0 {
				fmt.Fprintf(b, "\t; ")
				printConstant(b, f, c)
			}
		case OP_ADDI, OP_SHLI, OP_SHRI:
			fmt.Fprintf(b, "%d %d %d", a, bb, sc)
		case OP_ADDK, OP_SUBK, OP_MULK, OP_MODK, OP_POWK, OP_DIVK, OP_IDIVK,
			OP_BANDK, OP_BORK, OP_BXORK:
			fmt.Fprintf(b, "%d %d %d", a, bb, c)
			fmt.Fprintf(b, "\t; ")
			printConstant(b, f, c)
		case OP_ADD, OP_SUB, OP_MUL, OP_MOD, OP_POW, OP_DIV, OP_IDIV,
			OP_BAND, OP_BOR, OP_BXOR, OP_SHL, OP_SHR:
			fmt.Fprintf(b, "%d %d %d", a, bb, c)
		case OP_MMBIN:
			fmt.Fprintf(b, "%d %d %d", a, bb, c)
			fmt.Fprintf(b, "\t; %s", eventName(c))
		case OP_MMBINI:
			fmt.Fprintf(b, "%d %d %d %d", a, sb, c, isk)
			fmt.Fprintf(b, "\t; %s", eventName(c))
			if isk != 0 {
				fmt.Fprintf(b, " flip")
			}
		case OP_MMBINK:
			fmt.Fprintf(b, "%d %d %d %d", a, bb, c, isk)
			fmt.Fprintf(b, "\t; %s ", eventName(c))
			printConstant(b, f, bb)
			if isk != 0 {
				fmt.Fprintf(b, " flip")
			}
		case OP_UNM, OP_BNOT, OP_NOT, OP_LEN, OP_CONCAT:
			fmt.Fprintf(b, "%d %d", a, bb)
		case OP_CLOSE, OP_TBC:
			fmt.Fprintf(b, "%d", a)
		case OP_JMP:
			fmt.Fprintf(b, "%d", GETARG_sJ(i))
			fmt.Fprintf(b, "\t; to %d", GETARG_sJ(i)+pc+2)
		case OP_EQ, OP_LT, OP_LE:
			fmt.Fprintf(b, "%d %d %d", a, bb, isk)
		case OP_EQK:
			fmt.Fprintf(b, "%d %d %d", a, bb, isk)
			fmt.Fprintf(b, "\t; ")
			printConstant(b, f, bb)
		case OP_EQI, OP_LTI, OP_LEI, OP_GTI, OP_GEI:
			fmt.Fprintf(b, "%d %d %d", a, sb, isk)
		case OP_TEST:
			fmt.Fprintf(b, "%d %d", a, isk)
		case OP_TESTSET:
			fmt.Fprintf(b, "%d %d %d", a, bb, isk)
		case OP_CALL:
			fmt.Fprintf(b, "%d %d %d", a, bb, c)
			fmt.Fprintf(b, "\t; ")
			if bb == 0 {
				fmt.Fprintf(b, "all in ")
			} else {
				fmt.Fprintf(b, "%d in ", bb-1)
			}
			if c == 0 {
				fmt.Fprintf(b, "all out")
			} else {
				fmt.Fprintf(b, "%d out", c-1)
			}
		case OP_TAILCALL:
			fmt.Fprintf(b, "%d %d %d%s", a, bb, c, iskStr(isk))
			fmt.Fprintf(b, "\t; %d in", bb-1)
		case OP_RETURN:
			fmt.Fprintf(b, "%d %d %d%s", a, bb, c, iskStr(isk))
			fmt.Fprintf(b, "\t; ")
			if bb == 0 {
				fmt.Fprintf(b, "all out")
			} else {
				fmt.Fprintf(b, "%d out", bb-1)
			}
		case OP_RETURN0:
		case OP_RETURN1:
			fmt.Fprintf(b, "%d", a)
		case OP_FORLOOP, OP_FORPREP, OP_TFORPREP, OP_TFORLOOP:
			fmt.Fprintf(b, "%d %d", a, bx)
			switch o {
			case OP_FORLOOP:
				fmt.Fprintf(b, "\t; to %d", pc-bx+2)
			case OP_FORPREP:
				fmt.Fprintf(b, "\t; exit to %d", pc+bx+3)
			case OP_TFORPREP:
				fmt.Fprintf(b, "\t; to %d", pc+bx+2)
			case OP_TFORLOOP:
				fmt.Fprintf(b, "\t; to %d", pc-bx+2)
			}
		case OP_TFORCALL:
			fmt.Fprintf(b, "%d %d", a, c)
		case OP_SETLIST:
			fmt.Fprintf(b, "%d %d %d%s", a, vb, vc, iskStr(isk))
			if isk != 0 {
				fmt.Fprintf(b, "\t; %d", c+GETARG_Ax(code[pc+1])*(MAXARG_C+1))
			}
		case OP_CLOSURE:
			fmt.Fprintf(b, "%d %d", a, bx)
			fmt.Fprintf(b, "\t; 0x0")
		case OP_VARARG:
			fmt.Fprintf(b, "%d %d %d%s", a, bb, c, iskStr(isk))
			fmt.Fprintf(b, "\t; ")
			if c == 0 {
				fmt.Fprintf(b, "all out")
			} else {
				fmt.Fprintf(b, "%d out", c-1)
			}
		case OP_ERRNNIL:
			fmt.Fprintf(b, "%d %d", a, bx)
			fmt.Fprintf(b, "\t; ")
			if bx == 0 {
				fmt.Fprintf(b, "?")
			} else {
				printConstant(b, f, bx-1)
			}
		case OP_EXTRAARG:
			fmt.Fprintf(b, "%d", ax)
		}
		fmt.Fprintf(b, "\n")
	}
}

func printDebug(b *strings.Builder, f *Proto) {
	fmt.Fprintf(b, "constants (%d) for 0x0:\n", f.Sizek)
	for i := 0; i < f.Sizek; i++ {
		fmt.Fprintf(b, "\t%d\t", i)
		printType(b, f, i)
		printConstant(b, f, i)
		fmt.Fprintf(b, "\n")
	}
	fmt.Fprintf(b, "locals (%d) for 0x0:\n", f.Sizelocvars)
	for i := 0; i < f.Sizelocvars; i++ {
		lv := protoLocvars(f)[i]
		name := "-"
		if lv.Varname != nil {
			name = goBytes(getstr(lv.Varname), int(tsslen(lv.Varname)))
		}
		fmt.Fprintf(b, "\t%d\t%s\t%d\t%d\n", i, name, lv.Startpc+1, lv.Endpc+1)
	}
	fmt.Fprintf(b, "upvalues (%d) for 0x0:\n", f.Sizeupvalues)
	for i := 0; i < f.Sizeupvalues; i++ {
		uv := protoUpvalues(f)[i]
		name := "-"
		if uv.Name != nil {
			name = goBytes(getstr(uv.Name), int(tsslen(uv.Name)))
		}
		fmt.Fprintf(b, "\t%d\t%s\t%d\t%d\n", i, name, uv.Instack, uv.Idx)
	}
}

func printType(b *strings.Builder, f *Proto, i int) {
	o := &protoK(f)[i]
	switch ttypetag(o) {
	case LUA_VNIL:
		fmt.Fprintf(b, "N")
	case LUA_VFALSE, LUA_VTRUE:
		fmt.Fprintf(b, "B")
	case LUA_VNUMFLT:
		fmt.Fprintf(b, "F")
	case LUA_VNUMINT:
		fmt.Fprintf(b, "I")
	case LUA_VSHRSTR, LUA_VLNGSTR:
		fmt.Fprintf(b, "S")
	default:
		fmt.Fprintf(b, "?%d", ttypetag(o))
	}
	fmt.Fprintf(b, "\t")
}

func printConstant(b *strings.Builder, f *Proto, i int) {
	o := &protoK(f)[i]
	switch ttypetag(o) {
	case LUA_VNIL:
		fmt.Fprintf(b, "nil")
	case LUA_VFALSE:
		fmt.Fprintf(b, "false")
	case LUA_VTRUE:
		fmt.Fprintf(b, "true")
	case LUA_VNUMFLT:
		buff := luaO_number2str(fltvalue(o))
		if strings.TrimLeft(buff, "-0123456789") == "" {
			buff += ".0"
		}
		fmt.Fprintf(b, "%s", buff)
	case LUA_VNUMINT:
		fmt.Fprintf(b, "%d", ivalue(o))
	case LUA_VSHRSTR, LUA_VLNGSTR:
		fmt.Fprintf(b, "%s", quoteString(tsvalue(o)))
	default:
		fmt.Fprintf(b, "?%d", ttypetag(o))
	}
}

// pluralSuffix is C's SS(x): "" for 1, "s" otherwise.
func pluralSuffix(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// plusSuffix is C's "+" for vararg functions.
func plusSuffix(v bool) string {
	if v {
		return "+"
	}
	return ""
}

func quoteString(ts *TString) string {
	var sb strings.Builder
	s := goBytes(getstr(ts), int(tsslen(ts)))
	sb.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			sb.WriteString("\\\"")
		case '\\':
			sb.WriteString("\\\\")
		case '\a':
			sb.WriteString("\\a")
		case '\b':
			sb.WriteString("\\b")
		case '\f':
			sb.WriteString("\\f")
		case '\n':
			sb.WriteString("\\n")
		case '\r':
			sb.WriteString("\\r")
		case '\t':
			sb.WriteString("\\t")
		case '\v':
			sb.WriteString("\\v")
		default:
			if c >= 0x20 && c < 0x7f {
				sb.WriteByte(c)
			} else {
				fmt.Fprintf(&sb, "\\%03d", c)
			}
		}
	}
	sb.WriteByte('"')
	return sb.String()
}

func upvalName(f *Proto, i int) string {
	uv := protoUpvalues(f)[i]
	if uv.Name != nil {
		return goBytes(getstr(uv.Name), int(tsslen(uv.Name)))
	}
	return "-"
}

func eventName(i int) string {
	if i >= 0 && i < TM_N {
		return luaT_eventname[i]
	}
	return "?"
}

func iskStr(k int) string {
	if k != 0 {
		return "k"
	}
	return ""
}

// luaO_number2str formats a number like C LUA_NUMBER_FMT (%.15g).
func luaO_number2str(n Number) string {
	return fmt.Sprintf("%.15g", n)
}
