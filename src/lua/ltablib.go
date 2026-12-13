// LuaPort: resources/lua-5.5.1/src/ltablib.c
//
// 1:1 port of the Lua 5.5.1 table library: concat, create, insert, pack,
// unpack, remove, move, sort.
//
// See PORTING.md for the porting plan and conventions.

package lua

// Operations that an object must define to mimic a table.
const (
	TAB_R = 1
	TAB_W = 2
	TAB_L = 4
)

// aux_getn gets the length with checktab + luaL_len.
func aux_getn(L *State, n, w int) Integer {
	checktab(L, n, w|TAB_L)
	return LuaL_Len(L, n)
}

// checkfield checks whether a metamethod field exists.
func checkfield(L *State, key *byte, n int) int {
	PushString(L, key)
	if RawGet(L, -n) != LUA_TNIL {
		return 1
	}
	return 0
}

// checktab checks that arg is a table or behaves like one.
func checktab(L *State, arg, what int) {
	tp := Type(L, arg)
	if tp != LUA_TTABLE {
		n := 1 // number of elements to pop (metatable)
		ok := GetMetatable(L, arg) != 0
		// C: checkfield(L, key, ++n) — n increments per CHECKED field, so
		// skipped fields (TAB_W/TAB_L absent) do not shift the offset.
		if ok && what&TAB_R != 0 {
			n++
			ok = checkfield(L, bytePtrFromString("__index"), n) != 0
		}
		if ok && what&TAB_W != 0 {
			n++
			ok = checkfield(L, bytePtrFromString("__newindex"), n) != 0
		}
		if ok && what&TAB_L != 0 && tp != LUA_TSTRING {
			n++
			ok = checkfield(L, bytePtrFromString("__len"), n) != 0
		}
		if ok {
			Pop(L, n) // pop metatable and tested metamethods
		} else {
			LuaL_CheckType(L, arg, LUA_TTABLE) // force an error
		}
	}
}

// tcreate is table.create.
func tcreate(L *State) int {
	sizeseq := Unsigned(LuaL_CheckInteger(L, 1))
	sizerest := Unsigned(LuaL_OptInteger(L, 2, 0))
	LuaL_ArgCheck(L, sizeseq <= Unsigned(INT_MAX), 1, bytePtrFromString("out of range"))
	LuaL_ArgCheck(L, sizerest <= Unsigned(INT_MAX), 2, bytePtrFromString("out of range"))
	NewTable(L, int(sizeseq), int(sizerest))
	return 1
}

const INT_MAX = 2147483647

// tinsert is table.insert.
func tinsert(L *State) int {
	var pos Integer
	e := aux_getn(L, 1, TAB_R|TAB_W)
	e = Integer(uint64(e) + 1)
	switch GetTop(L) {
	case 2:
		pos = e
	case 3:
		var i Integer
		pos = LuaL_CheckInteger(L, 2)
		LuaL_ArgCheck(L, Unsigned(pos)-1 < Unsigned(e), 2, bytePtrFromString("position out of bounds"))
		for i = e; i > pos; i-- {
			GetI(L, 1, i-1)
			SetI(L, 1, i)
		}
	default:
		return LuaL_Error(L, bytePtrFromString("wrong number of arguments to 'insert'"))
	}
	SetI(L, 1, pos)
	return 0
}

// tremove is table.remove.
func tremove(L *State) int {
	size := aux_getn(L, 1, TAB_R|TAB_W)
	pos := LuaL_OptInteger(L, 2, size)
	if pos != size {
		LuaL_ArgCheck(L, Unsigned(pos)-1 <= Unsigned(size), 2, bytePtrFromString("position out of bounds"))
	}
	GetI(L, 1, pos)
	for ; pos < size; pos++ {
		GetI(L, 1, pos+1)
		SetI(L, 1, pos)
	}
	PushNil(L)
	SetI(L, 1, pos)
	return 1
}

// tmove is table.move.
func tmove(L *State) int {
	f := LuaL_CheckInteger(L, 2)
	e := LuaL_CheckInteger(L, 3)
	t := LuaL_CheckInteger(L, 4)
	tt := 1
	if !IsNoneOrNil(L, 5) {
		tt = 5
	}
	checktab(L, 1, TAB_R)
	checktab(L, tt, TAB_W)
	if e >= f {
		var n, i Integer
		LuaL_ArgCheck(L, f > 0 || e < LUA_MAXINTEGER+f, 3, bytePtrFromString("too many elements to move"))
		n = e - f + 1
		LuaL_ArgCheck(L, t <= LUA_MAXINTEGER-n+1, 4, bytePtrFromString("destination wrap around"))
		if t > e || t <= f || (tt != 1 && Compare(L, 1, tt, LUA_OPEQ) == 0) {
			for i = 0; i < n; i++ {
				pollLibrary(L)
				GetI(L, 1, f+i)
				SetI(L, tt, t+i)
			}
		} else {
			for i = n - 1; i >= 0; i-- {
				pollLibrary(L)
				GetI(L, 1, f+i)
				SetI(L, tt, t+i)
			}
		}
	}
	PushValue(L, tt)
	return 1
}

// addfield adds a field to a buffer for concat.
func addfield(L *State, b *LuaL_Buffer, i Integer) {
	GetI(L, 1, i)
	if IsString(L, -1) == 0 {
		LuaL_Error(L, bytePtrFromString("invalid value (%s) at index %d in table for 'concat'"),
			bytePtrFromString(ttypename(ttype(index2value(L, -1)))), i)
	}
	LuaL_AddValue(b)
}

// tconcat is table.concat.
func tconcat(L *State) int {
	var b LuaL_Buffer
	last := aux_getn(L, 1, TAB_R)
	var lsep uint64
	sep := LuaL_OptLString(L, 2, bytePtrFromString(""), &lsep)
	i := LuaL_OptInteger(L, 3, 1)
	last = LuaL_OptInteger(L, 4, last)
	LuaL_BuffInit(L, &b)
	for ; i < last; i++ {
		addfield(L, &b, i)
		LuaL_AddLString(&b, sep, lsep)
	}
	if i == last {
		addfield(L, &b, i)
	}
	LuaL_PushResult(&b)
	return 1
}

// tpack is table.pack.
func tpack(L *State) int {
	n := GetTop(L)
	NewTable(L, n, 1)
	Insert(L, 1)
	for i := n; i >= 1; i-- {
		SetI(L, 1, Integer(i))
	}
	PushInteger(L, Integer(n))
	SetField(L, 1, bytePtrFromString("n"))
	return 1
}

// tunpack is table.unpack.
func tunpack(L *State) int {
	var n Unsigned
	len := aux_getn(L, 1, TAB_R)
	i := LuaL_OptInteger(L, 2, 1)
	e := LuaL_Opt(L, LuaL_CheckInteger, 3, len)
	if i > e {
		return 0
	}
	n = Unsigned(e) - Unsigned(i)
	if n >= Unsigned(INT_MAX) || CheckStack(L, int(n)+1) == 0 {
		return LuaL_Error(L, bytePtrFromString("too many results to unpack"))
	}
	for ; i < e; i++ {
		GetI(L, 1, i)
	}
	GetI(L, 1, e)
	return int(n) + 1
}

// ---- Quicksort --------------------------------------------------------------

type IdxT = uint32

// set2 sets t[i] = t[j] using the two values.
func set2(L *State, i, j IdxT) {
	SetI(L, 1, Integer(i))
	SetI(L, 1, Integer(j))
}

// sortComp returns whether a < b according to the sort order.
func sortComp(L *State, a, b int) int {
	if IsNil(L, 2) {
		return Compare(L, a, b, LUA_OPLT)
	}
	var res int
	PushValue(L, 2)
	PushValue(L, a-1)
	PushValue(L, b-2)
	Call(L, 2, 1)
	res = ToBoolean(L, -1)
	Pop(L, 1)
	return res
}

const RANLIMIT = 100

// partition does the quicksort partition.
func partition(L *State, lo, up IdxT) IdxT {
	i := lo
	j := up - 1
	for {
		for {
			i++
			GetI(L, 1, Integer(i))
			if sortComp(L, -1, -2) == 0 {
				break
			}
			if i == up-1 {
				LuaL_Error(L, bytePtrFromString("invalid order function for sorting"))
			}
			Pop(L, 1)
		}
		for {
			j--
			GetI(L, 1, Integer(j))
			if sortComp(L, -3, -1) == 0 {
				break
			}
			if j < i {
				LuaL_Error(L, bytePtrFromString("invalid order function for sorting"))
			}
			Pop(L, 1)
		}
		if j < i {
			Pop(L, 1)
			set2(L, up-1, i)
			return i
		}
		set2(L, i, j)
	}
}

// choosePivot chooses an element in the middle of [lo,up].
func choosePivot(lo, up IdxT, rnd uint32) IdxT {
	r4 := (up - lo) / 4
	p := (rnd^lo^up)%(r4*2) + (lo + r4)
	lua_assert(lo+r4 <= p && p <= up-r4)
	return p
}

// auxsort is the recursive quicksort.
func auxsort(L *State, lo, up IdxT, rnd uint32) {
	for lo < up {
		var p, n IdxT
		GetI(L, 1, Integer(lo))
		GetI(L, 1, Integer(up))
		if sortComp(L, -1, -2) != 0 {
			set2(L, lo, up)
		} else {
			Pop(L, 2)
		}
		if up-lo == 1 {
			return
		}
		if up-lo < RANLIMIT || rnd == 0 {
			p = (lo + up) / 2
		} else {
			p = choosePivot(lo, up, rnd)
		}
		GetI(L, 1, Integer(p))
		GetI(L, 1, Integer(lo))
		if sortComp(L, -2, -1) != 0 {
			set2(L, p, lo)
		} else {
			Pop(L, 1)
			GetI(L, 1, Integer(up))
			if sortComp(L, -1, -2) != 0 {
				set2(L, p, up)
			} else {
				Pop(L, 2)
			}
		}
		if up-lo == 2 {
			return
		}
		GetI(L, 1, Integer(p))
		PushValue(L, -1)
		GetI(L, 1, Integer(up-1))
		set2(L, p, up-1)
		p = partition(L, lo, up)
		if p-lo < up-p {
			auxsort(L, lo, p-1, rnd)
			n = p - lo
			lo = p + 1
		} else {
			auxsort(L, p+1, up, rnd)
			n = up - p
			up = p - 1
		}
		if (up-lo)/128 > n {
			rnd = LuaL_MakeSeed(L)
		}
	}
}

// sort is table.sort.
func sort(L *State) int {
	n := aux_getn(L, 1, TAB_R|TAB_W)
	if n > 1 {
		LuaL_ArgCheck(L, n < INT_MAX, 1, bytePtrFromString("array too big"))
		if !IsNoneOrNil(L, 2) {
			LuaL_CheckType(L, 2, LUA_TFUNCTION)
		}
		SetTop(L, 2)
		auxsort(L, 1, IdxT(n), 0)
	}
	return 0
}

var tabFuncs = []LuaL_Reg{
	{"concat", tconcat},
	{"create", tcreate},
	{"insert", tinsert},
	{"pack", tpack},
	{"unpack", tunpack},
	{"remove", tremove},
	{"move", tmove},
	{"sort", sort},
	{"", nil},
}

// luaopen_table opens the table library.
func luaopen_table(L *State) int {
	LuaL_NewLib(L, tabFuncs)
	return 1
}
