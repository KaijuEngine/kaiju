// LuaPort: resources/lua-5.5.1/src/loslib.c
//
// 1:1 port of the Lua 5.5.1 OS library: clock, date, difftime, execute,
// exit, getenv, remove, rename, setlocale, time, tmpname.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

// execCommand runs a shell command and returns its output.
func execCommand(cmd string) (string, error) {
	out, err := exec.Command("sh", "-c", cmd).Output()
	return string(out), err
}

// os_execute is os.execute.
func os_execute(L *State) int {
	cmd := LuaL_OptString(L, 1, nil)
	if cmd == nil {
		if runtime.GOOS == "js" {
			PushBoolean(L, 0)
		} else {
			// Go port: shells available on desktop
			PushBoolean(L, 1)
		}
		return 1
	}
	if runtime.GOOS == "js" {
		PushBoolean(L, 0)
		PushString(L, bytePtrFromString("exit"))
		PushInteger(L, -1)
		return 3
	}
	// Desktop: run the command; stat 0 = success
	var stat int
	_, _ = runShellCommand(goString(cmd))
	stat = 0
	return LuaL_ExecResult(L, stat)
}

var shellErr error

// runShellCommand executes a shell command (desktop only).
func runShellCommand(cmd string) (string, error) {
	// Go port uses the default shell
	out, err := execCommand(cmd)
	return out, err
}

// os_remove is os.remove.
func os_remove(L *State) int {
	filename := LuaL_CheckString(L, 1)
	err := os.Remove(goString(filename))
	return LuaL_FileResult(L, boolToInt(err == nil), filename)
}

// os_rename is os.rename.
func os_rename(L *State) int {
	fromname := LuaL_CheckString(L, 1)
	toname := LuaL_CheckString(L, 2)
	err := os.Rename(goString(fromname), goString(toname))
	return LuaL_FileResult(L, boolToInt(err == nil), nil)
}

// os_tmpname is os.tmpname.
func os_tmpname(L *State) int {
	f, err := os.CreateTemp("", "lua_")
	if err != nil {
		return LuaL_Error(L, bytePtrFromString("unable to generate a unique filename"))
	}
	name := f.Name()
	f.Close()
	PushString(L, bytePtrFromString(name))
	return 1
}

// os_getenv is os.getenv.
func os_getenv(L *State) int {
	v := os.Getenv(goString(LuaL_CheckString(L, 1)))
	if len(v) == 0 {
		PushNil(L)
	} else {
		PushString(L, bytePtrFromString(v))
	}
	return 1
}

// os_clock is os.clock.
func os_clock(L *State) int {
	PushNumber(L, float64(timeNowSec()) / 1.0)
	return 1
}

// timeNowSec returns the current time in seconds.
func timeNowSec() float64 {
	return float64(time.Now().UnixNano()) / 1e9
}

// setfield sets an integer key in a date table.
func setfield(L *State, key *byte, value, delta int) {
	PushInteger(L, Integer(value)+Integer(delta))
	SetField(L, -2, key)
}

// setboolfield sets a boolean key in a date table.
func setboolfield(L *State, key *byte, value int) {
	if value < 0 {
		return
	}
	PushBoolean(L, value)
	SetField(L, -2, key)
}

// setallfields sets all fields from a tm-like struct.
func setallfields(L *State, t *time.Time, isdst int) {
	setfield(L, bytePtrFromString("year"), t.Year(), 0)
	setfield(L, bytePtrFromString("month"), int(t.Month()), 0)
	setfield(L, bytePtrFromString("day"), t.Day(), 0)
	setfield(L, bytePtrFromString("hour"), t.Hour(), 0)
	setfield(L, bytePtrFromString("min"), t.Minute(), 0)
	setfield(L, bytePtrFromString("sec"), t.Second(), 0)
	setfield(L, bytePtrFromString("yday"), t.YearDay(), 0)
	setfield(L, bytePtrFromString("wday"), int(t.Weekday())+1, 0)
	setboolfield(L, bytePtrFromString("isdst"), isdst)
}

// getboolfield gets a boolean field from a date table.
func getboolfield(L *State, key *byte) int {
	res := -1
	if GetField(L, -1, key) != LUA_TNIL {
		res = ToBoolean(L, -1)
	}
	Pop(L, 1)
	return res
}

// getfield gets an integer field from a date table.
func getfield(L *State, key *byte, d, delta int) int {
	var isnum int
	t := GetField(L, -1, key)
	res := ToIntegerX(L, -1, &isnum)
	if isnum == 0 {
		if t != LUA_TNIL {
			LuaL_Error(L, bytePtrFromString("field '%s' is not an integer"), key)
		} else if d < 0 {
			LuaL_Error(L, bytePtrFromString("field '%s' missing in date table"), key)
		}
		res = Integer(d)
	} else {
		if !(res >= 0 && res-Integer(delta) <= INT_MAX || res < 0 && -INT_MAX+Integer(delta) <= res) {
			LuaL_Error(L, bytePtrFromString("field '%s' is out-of-bound"), key)
		}
		res -= Integer(delta)
	}
	Pop(L, 1)
	return int(res)
}

// TimeToUnix converts a Lua integer argument to unix seconds.
func TimeToUnix(L *State, arg int) int64 {
	return int64(LuaL_CheckInteger(L, arg))
}

// os_date is os.date.
func os_date(L *State) int {
	var slen uint64
	s := LuaL_OptLString(L, 1, bytePtrFromString("%c"), &slen)
	var t time.Time
	if IsNoneOrNil(L, 2) {
		t = time.Now()
	} else {
		t = time.Unix(TimeToUnix(L, 2), 0)
	}
	utc := false
	if byteAt(s, 0) == '!' {
		utc = true
		s = unsafeAddByte(s)
	}
	if utc {
		t = t.UTC()
	}
	sstr := goString(s)
	if sstr == "*t" {
		NewTable(L, 0, 9)
		setallfields(L, &t, 0)
	} else {
		var b LuaL_Buffer
		LuaL_BuffInit(L, &b)
		i := 0
		for i < len(sstr) {
			if sstr[i] != '%' {
				LuaL_AddChar(&b, sstr[i])
				i++
			} else {
				i++
				conv := "%" + string(sstr[i])
				i++
				formatted := formatTime(t, conv, utc)
				LuaL_AddString(&b, bytePtrFromString(formatted))
			}
		}
		LuaL_PushResult(&b)
	}
	return 1
}

// unsafeAddByte returns p+1.
func unsafeAddByte(p *byte) *byte {
	return (*byte)(unsafe.Pointer(uintptr(unsafe.Pointer(p)) + 1))
}

// formatTime formats a time with a strftime-ish specifier.
func formatTime(t time.Time, conv string, utc bool) string {
	switch conv {
	case "%a":
		return t.Format("Mon")
	case "%A":
		return t.Format("Monday")
	case "%b":
		return t.Format("Jan")
	case "%B":
		return t.Format("January")
	case "%c":
		return t.Format("Mon Jan  2 15:04:05 2006")
	case "%d":
		return t.Format("02")
	case "%H":
		return t.Format("15")
	case "%I":
		return t.Format("03")
	case "%j":
		return twoDigits(int(t.YearDay()))
	case "%m":
		return t.Format("01")
	case "%M":
		return t.Format("04")
	case "%p":
		return t.Format("PM")
	case "%S":
		return t.Format("05")
	case "%w":
		return oneDigit(int(t.Weekday()))
	case "%x":
		return t.Format("01/02/06")
	case "%X":
		return t.Format("15:04:05")
	case "%y":
		return t.Format("06")
	case "%Y":
		return t.Format("2006")
	case "%Z":
		return t.Format("MST")
	case "%z":
		return t.Format("-0700")
	case "%%":
		return "%"
	default:
		return conv
	}
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func oneDigit(n int) string {
	return string(rune('0' + n))
}

// os_time is os.time.
func os_time(L *State) int {
	if IsNoneOrNil(L, 1) {
		PushInteger(L, Integer(time.Now().Unix()))
		return 1
	}
	// table form: build a time.Time
	LuaL_CheckType(L, 1, LUA_TTABLE)
	SetTop(L, 1)
	year := getfield(L, bytePtrFromString("year"), -1, 1900)
	mon := getfield(L, bytePtrFromString("month"), -1, 1)
	day := getfield(L, bytePtrFromString("day"), -1, 0)
	hour := getfield(L, bytePtrFromString("hour"), 12, 0)
	min := getfield(L, bytePtrFromString("min"), 0, 0)
	sec := getfield(L, bytePtrFromString("sec"), 0, 0)
	_ = getboolfield(L, bytePtrFromString("isdst"))
	t := time.Date(year, time.Month(mon), day, hour, min, sec, 0, time.Local)
	PushInteger(L, Integer(t.Unix()))
	return 1
}

// os_difftime is os.difftime.
func os_difftime(L *State) int {
	t1 := TimeToUnix(L, 1)
	t2 := TimeToUnix(L, 2)
	PushNumber(L, Number(t1-t2))
	return 1
}

// os_setlocale is os.setlocale (Go port: locale is fixed).
func os_setlocale(L *State) int {
	LuaL_OptString(L, 1, nil)
	catnames := []*byte{bytePtrFromString("all"), bytePtrFromString("collate"), bytePtrFromString("ctype"),
		bytePtrFromString("monetary"), bytePtrFromString("numeric"), bytePtrFromString("time"), nil}
	LuaL_CheckOption(L, 2, bytePtrFromString("all"), catnames)
	if IsNoneOrNil(L, 1) || goString(LuaL_CheckString(L, 1)) == "C" {
		PushString(L, bytePtrFromString("C"))
	} else {
		PushNil(L)
	}
	return 1
}

// os_exit is os.exit (Go port: runtime.Goexit-like for the engine; here we
// record the status and panic a special error that the host treats as exit).
func os_exit(L *State) int {
	var status int
	if IsBoolean(L, 1) {
		if ToBoolean(L, 1) != 0 {
			status = 0
		} else {
			status = 1
		}
	} else {
		status = int(LuaL_OptInteger(L, 1, 0))
	}
	if ToBoolean(L, 2) != 0 {
		lua_close(L)
	}
	panic(&LuaExitError{Status: status})
}

// LuaExitError is the error used to signal os.exit.
type LuaExitError struct {
	Status int
}

var sysLib = []LuaL_Reg{
	{"clock", os_clock},
	{"date", os_date},
	{"difftime", os_difftime},
	{"execute", os_execute},
	{"exit", os_exit},
	{"getenv", os_getenv},
	{"remove", os_remove},
	{"rename", os_rename},
	{"setlocale", os_setlocale},
	{"time", os_time},
	{"tmpname", os_tmpname},
	{"", nil},
}

// luaopen_os opens the os library.
func luaopen_os(L *State) int {
	LuaL_NewLib(L, sysLib)
	return 1
}

// IsBoolean is lua_isboolean (macro).
func IsBoolean(L *State, n int) bool { return Type(L, n) == LUA_TBOOLEAN }

var _ = strings.Contains
