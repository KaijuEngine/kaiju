// LuaPort: resources/lua-5.5.1/src/lmathlib.c
//
// 1:1 port of the Lua 5.5.1 math library, including the xoshiro256**
// pseudo-random number generator (64-bit implementation; the port uses Go
// uint64 natively).
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"math"
	"unsafe"
)

const mathPI = 3.141592653589793238462643383279502884

// math_abs is math.abs.
func math_abs(L *State) int {
	if IsInteger(L, 1) != 0 {
		n := ToIntegerX(L, 1, nil)
		if n < 0 {
			n = Integer(0 - Unsigned(n))
		}
		PushInteger(L, n)
	} else {
		PushNumber(L, math.Abs(LuaL_CheckNumber(L, 1)))
	}
	return 1
}

// math_unary pushes the unary math result.
func math_unary(L *State, f func(float64) float64) int {
	PushNumber(L, f(LuaL_CheckNumber(L, 1)))
	return 1
}

func math_sin(L *State) int    { return math_unary(L, math.Sin) }
func math_cos(L *State) int    { return math_unary(L, math.Cos) }
func math_tan(L *State) int    { return math_unary(L, math.Tan) }
func math_asin(L *State) int   { return math_unary(L, math.Asin) }
func math_acos(L *State) int   { return math_unary(L, math.Acos) }
func math_sqrt(L *State) int   { return math_unary(L, math.Sqrt) }
func math_exp(L *State) int    { return math_unary(L, math.Exp) }
func math_cosh(L *State) int   { return math_unary(L, math.Cosh) }
func math_sinh(L *State) int   { return math_unary(L, math.Sinh) }
func math_tanh(L *State) int   { return math_unary(L, math.Tanh) }
func math_log10(L *State) int  { return math_unary(L, math.Log10) }

// math_atan is math.atan.
func math_atan(L *State) int {
	y := LuaL_CheckNumber(L, 1)
	x := LuaL_OptNumber(L, 2, 1)
	PushNumber(L, math.Atan2(y, x))
	return 1
}

// math_pow is math.pow.
func math_pow(L *State) int {
	x := LuaL_CheckNumber(L, 1)
	y := LuaL_CheckNumber(L, 2)
	PushNumber(L, math.Pow(x, y))
	return 1
}

// math_toint is math.tointeger.
func math_toint(L *State) int {
	var valid int
	n := ToIntegerX(L, 1, &valid)
	if valid != 0 {
		PushInteger(L, n)
	} else {
		LuaL_CheckAny(L, 1)
		LuaL_PushFail(L)
	}
	return 1
}

// pushnumint pushes d as integer if it fits, else as float.
func pushnumint(L *State, d Number) {
	var n Integer
	if lua_numbertointeger(d, &n) != 0 {
		PushInteger(L, n)
	} else {
		PushNumber(L, d)
	}
}

// math_floor is math.floor.
func math_floor(L *State) int {
	if IsInteger(L, 1) != 0 {
		SetTop(L, 1)
	} else {
		d := math.Floor(LuaL_CheckNumber(L, 1))
		pushnumint(L, d)
	}
	return 1
}

// math_ceil is math.ceil.
func math_ceil(L *State) int {
	if IsInteger(L, 1) != 0 {
		SetTop(L, 1)
	} else {
		d := math.Ceil(LuaL_CheckNumber(L, 1))
		pushnumint(L, d)
	}
	return 1
}

// math_fmod is math.fmod.
func math_fmod(L *State) int {
	if IsInteger(L, 1) != 0 && IsInteger(L, 2) != 0 {
		d := ToIntegerX(L, 2, nil)
		if Unsigned(d)+1 <= 1 {
			LuaL_ArgCheck(L, d != 0, 2, bytePtrFromString("zero"))
			PushInteger(L, 0)
		} else {
			PushInteger(L, ToIntegerX(L, 1, nil)%d)
		}
	} else {
		PushNumber(L, math.Mod(LuaL_CheckNumber(L, 1), LuaL_CheckNumber(L, 2)))
	}
	return 1
}

// math_modf is math.modf.
func math_modf(L *State) int {
	if IsInteger(L, 1) != 0 {
		SetTop(L, 1)
		PushNumber(L, 0)
	} else {
		n := LuaL_CheckNumber(L, 1)
		var ip Number
		if n < 0 {
			ip = math.Ceil(n)
		} else {
			ip = math.Floor(n)
		}
		pushnumint(L, ip)
		if n == ip {
			PushNumber(L, 0)
		} else {
			PushNumber(L, n-ip)
		}
	}
	return 2
}

// math_ult is math.ult.
func math_ult(L *State) int {
	a := LuaL_CheckInteger(L, 1)
	b := LuaL_CheckInteger(L, 2)
	PushBoolean(L, boolToInt(Unsigned(a) < Unsigned(b)))
	return 1
}

// math_log is math.log.
func math_log(L *State) int {
	x := LuaL_CheckNumber(L, 1)
	var res Number
	if IsNoneOrNil(L, 2) {
		res = math.Log(x)
	} else {
		base := LuaL_CheckNumber(L, 2)
		if base == 2 {
			res = math.Log2(x)
		} else if base == 10 {
			res = math.Log10(x)
		} else {
			res = math.Log(x) / math.Log(base)
		}
	}
	PushNumber(L, res)
	return 1
}

// math_deg is math.deg.
func math_deg(L *State) int {
	PushNumber(L, LuaL_CheckNumber(L, 1)*(180.0/mathPI))
	return 1
}

// math_rad is math.rad.
func math_rad(L *State) int {
	PushNumber(L, LuaL_CheckNumber(L, 1)*(mathPI/180.0))
	return 1
}

// math_frexp is math.frexp.
func math_frexp(L *State) int {
	x := LuaL_CheckNumber(L, 1)
	f, e := math.Frexp(x)
	PushNumber(L, f)
	PushInteger(L, Integer(e))
	return 2
}

// math_ldexp is math.ldexp.
func math_ldexp(L *State) int {
	x := LuaL_CheckNumber(L, 1)
	ep := int(LuaL_CheckInteger(L, 2))
	PushNumber(L, math.Ldexp(x, ep))
	return 1
}

// math_min is math.min.
func math_min(L *State) int {
	n := GetTop(L)
	imin := 1
	LuaL_ArgCheck(L, n >= 1, 1, bytePtrFromString("value expected"))
	for i := 2; i <= n; i++ {
		if Compare(L, i, imin, LUA_OPLT) != 0 {
			imin = i
		}
	}
	PushValue(L, imin)
	return 1
}

// math_max is math.max.
func math_max(L *State) int {
	n := GetTop(L)
	imax := 1
	LuaL_ArgCheck(L, n >= 1, 1, bytePtrFromString("value expected"))
	for i := 2; i <= n; i++ {
		if Compare(L, imax, i, LUA_OPLT) != 0 {
			imax = i
		}
	}
	PushValue(L, imax)
	return 1
}

// math_type is math.type.
func math_type(L *State) int {
	if Type(L, 1) == LUA_TNUMBER {
		if IsInteger(L, 1) != 0 {
			PushString(L, bytePtrFromString("integer"))
		} else {
			PushString(L, bytePtrFromString("float"))
		}
	} else {
		LuaL_CheckAny(L, 1)
		LuaL_PushFail(L)
	}
	return 1
}

// ---- xoshiro256** PRNG ------------------------------------------------------

// RanState is the Go port of the C ranState (4 x Rand64).
type RanState struct {
	S [4]uint64
}

// rotl rotates x left by n bits (64-bit).
func rotl(x uint64, n int) uint64 {
	return (x << n) | (x >> (64 - n))
}

// nextrand is the xoshiro256** step.
func nextrand(state *[4]uint64) uint64 {
	state0 := state[0]
	state1 := state[1]
	state2 := state[2] ^ state0
	state3 := state[3] ^ state1
	res := rotl(state1*5, 7) * 9
	state[0] = state0 ^ state3
	state[1] = state1 ^ state2
	state[2] = state2 ^ (state1 << 17)
	state[3] = rotl(state3, 45)
	return res
}

// scaleFIG is 2^(-FIGS); FIGS = 53 (double mantissa).
const (
	FIGS         = 53
	shift64_FIG  = 64 - FIGS
	scaleFigVal  = 1.0 / (float64(1 << (FIGS - 1)))
)

// scaleFIG is 2^(-FIGS) as a Number.
func scaleFIG() Number {
	return 0.5 * scaleFigVal
}

// I2d converts random bits to a float in [0,1).
func I2d(x uint64) Number {
	sx := int64(x >> shift64_FIG)
	res := Number(sx) * scaleFIG()
	if sx < 0 {
		res += 1.0
	}
	return res
}

// I2UInt converts a Rand64 to lua_Unsigned.
func I2UInt(x uint64) Unsigned { return Unsigned(x) }

// Int2I converts a lua_Unsigned to a Rand64.
func Int2I(x Unsigned) uint64 { return uint64(x) }

// project projects ran into [0,n], retrying as needed.
func project(ran Unsigned, n Unsigned, state *[4]uint64) Unsigned {
	lim := n
	sh := 1
	for (lim & (lim + 1)) != 0 {
		lim |= lim >> sh
		sh *= 2
	}
	for {
		ran &= lim
		if ran <= n {
			return ran
		}
		ran = I2UInt(nextrand(state))
	}
}

// math_random is math.random.
func math_random(L *State) int {
	var low, up Integer
	var p Unsigned
	state := (*RanState)(ToUserdata(L, luaUpvalueIndex(1)))
	rv := nextrand(&state.S)
	switch GetTop(L) {
	case 0:
		PushNumber(L, I2d(rv))
		return 1
	case 1:
		low = 1
		up = LuaL_CheckInteger(L, 1)
		if up == 0 {
			PushInteger(L, Integer(I2UInt(rv)))
			return 1
		}
	case 2:
		low = LuaL_CheckInteger(L, 1)
		up = LuaL_CheckInteger(L, 2)
	default:
		return LuaL_Error(L, bytePtrFromString("wrong number of arguments"))
	}
	LuaL_ArgCheck(L, low <= up, 1, bytePtrFromString("interval is empty"))
	p = project(I2UInt(rv), Unsigned(up)-Unsigned(low), &state.S)
	PushInteger(L, Integer(p+Unsigned(low)))
	return 1
}

// setseed sets the PRNG seed and discards initial values.
func setseed(L *State, state *[4]uint64, n1, n2 Unsigned) {
	state[0] = Int2I(n1)
	state[1] = Int2I(0xff)
	state[2] = Int2I(n2)
	state[3] = 0
	for i := 0; i < 16; i++ {
		nextrand(state)
	}
	PushInteger(L, Integer(n1))
	PushInteger(L, Integer(n2))
}

// math_randomseed is math.randomseed.
func math_randomseed(L *State) int {
	state := &(*RanState)(ToUserdata(L, luaUpvalueIndex(1))).S
	var n1, n2 Unsigned
	if IsNone(L, 1) {
		n1 = Unsigned(LuaL_MakeSeed(L))
		n2 = I2UInt(nextrand(state))
	} else {
		n1 = Unsigned(LuaL_CheckInteger(L, 1))
		n2 = Unsigned(LuaL_OptInteger(L, 2, 0))
	}
	setseed(L, state, n1, n2)
	return 2
}

var randFuncs = []LuaL_Reg{
	{"random", math_random},
	{"randomseed", math_randomseed},
	{"", nil},
}

// setrandfunc registers the random functions with state.
func setrandfunc(L *State) {
	state := (*RanState)(NewUserdataUV(L, uint64(unsafe.Sizeof(RanState{})), 0))
	setseed(L, &state.S, Unsigned(LuaL_MakeSeed(L)), 0)
	Pop(L, 2)
	LuaL_SetFuncs(L, randFuncs, 1)
}

var mathlib = []LuaL_Reg{
	{"abs", math_abs},
	{"acos", math_acos},
	{"asin", math_asin},
	{"atan", math_atan},
	{"ceil", math_ceil},
	{"cos", math_cos},
	{"deg", math_deg},
	{"exp", math_exp},
	{"tointeger", math_toint},
	{"floor", math_floor},
	{"fmod", math_fmod},
	{"frexp", math_frexp},
	{"ult", math_ult},
	{"ldexp", math_ldexp},
	{"log", math_log},
	{"max", math_max},
	{"min", math_min},
	{"modf", math_modf},
	{"rad", math_rad},
	{"sin", math_sin},
	{"sqrt", math_sqrt},
	{"tan", math_tan},
	{"type", math_type},
	// compatibility (LUA_COMPAT_MATHLIB)
	{"atan2", math_atan},
	{"cosh", math_cosh},
	{"sinh", math_sinh},
	{"tanh", math_tanh},
	{"pow", math_pow},
	{"log10", math_log10},
	// placeholders
	{"random", nil},
	{"randomseed", nil},
	{"pi", nil},
	{"huge", nil},
	{"maxinteger", nil},
	{"mininteger", nil},
	{"", nil},
}

// luaopen_math opens the math library.
func luaopen_math(L *State) int {
	LuaL_NewLib(L, mathlib)
	PushNumber(L, mathPI)
	SetField(L, -2, bytePtrFromString("pi"))
	PushNumber(L, math.Inf(1))
	SetField(L, -2, bytePtrFromString("huge"))
	PushInteger(L, LUA_MAXINTEGER)
	SetField(L, -2, bytePtrFromString("maxinteger"))
	PushInteger(L, LUA_MININTEGER)
	SetField(L, -2, bytePtrFromString("mininteger"))
	setrandfunc(L)
	return 1
}
