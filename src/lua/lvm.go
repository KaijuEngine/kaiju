// LuaPort: resources/lua-5.5.1/src/lvm.h
//
// 1:1 port of the Lua 5.5.1 header 'lvm.h'.
// VM constants + arithmetic helpers used by lobject.c (luaV_mod/idiv/
// shiftl/shiftr/modf), ported now so Phase 5's lobject.c functions compile.
//
// See PORTING.md for the porting plan and conventions.

package lua

import "math"

// Rounding modes for float->integer coercion.
const (
	F2Ieq = iota // no rounding; accepts only integral values
	F2Ifloor     // takes the floor of the number
	F2Iceil      // takes the ceiling of the number
)

const LUA_FLOORN2I = F2Ieq

func cvt2str(o *TValue) bool { return ttisnumber(o) }
func cvt2num(o *TValue) bool { return ttisstring(o) }

// ---- lvm.c arithmetic helpers (needed by lobject.c) --------------------------

// luaV_idiv returns floor(m/n) (integer division).
func luaV_idiv(L *State, m, n Integer) Integer {
	if Unsigned(n)+1 <= 1 { // special cases: -1 or 0
		if n == 0 {
			luaG_runerror(L, "attempt to divide by zero")
		}
		return intopSub(0, m) // n == -1; avoid overflow with 0x80000...//-1
	}
	q := m / n // perform C division
	if (m^n) < 0 && m%n != 0 {
		q--
	}
	return q
}

// luaV_mod returns m % n (floor-mod).
func luaV_mod(L *State, m, n Integer) Integer {
	if Unsigned(n)+1 <= 1 { // special cases: -1 or 0
		if n == 0 {
			luaG_runerror(L, "attempt to perform 'n%%0'")
		}
		return 0 // m % -1 == 0
	}
	r := m % n
	if r != 0 && (r^n) < 0 {
		r += n
	}
	return r
}

// luaV_modf returns float modulo.
func luaV_modf(L *State, m, n Number) Number {
	return luai_nummod(m, n)
}

func mathModImpl(a, b float64) float64 { return math.Mod(a, b) }

// luaV_shiftl shifts left; negative y shifts right.
func luaV_shiftl(x, y Integer) Integer {
	const NBITS = 64
	if y < 0 {
		if y <= -NBITS {
			return 0
		}
		return Integer(Unsigned(x) >> uint(-y))
	}
	if y >= NBITS {
		return 0
	}
	return Integer(Unsigned(x) << uint(y))
}

// luaV_shiftr shifts right (same as shift left with negative 'y').
func luaV_shiftr(x, y Integer) Integer {
	return luaV_shiftl(x, intopSub(0, y))
}

// luai_nummod implements C's fmod + correction (from llimits.h).
func luai_nummod(a, b Number) Number {
	r := mathModImpl(float64(a), float64(b))
	if (r > 0 && b < 0) || (r < 0 && b > 0) {
		r += float64(b)
	}
	return Number(r)
}
