// LuaPort: resources/lua-5.5.1/src/liolib.c
//
// 1:1 port of the Lua 5.5.1 I/O library: file handles (userdata with
// LUA_FILEHANDLE metatable), io.open/read/write/close/lines/input/output,
// f:read/write/lines/seek/close/flush/setvbuf.
//
// The C FILE* is represented by *os.File in the Go port (kept in the
// LuaL_Stream userdata). Platform-specific behavior (popen, setvbuf,
// tmpfile) is stubbed or mapped.
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"io"
	"os"
	"strings"
	"unsafe"
)

const IO_PREFIX = "_IO_"
const IO_INPUT = IO_PREFIX + "input"
const IO_OUTPUT = IO_PREFIX + "output"

// LStream is the Lua file handle (luaL_Stream).
type LStream struct {
	F      *os.File
	Closef CFunction
}

// tolstream gets the file stream from index 1.
func tolstream(L *State) *LStream {
	return (*LStream)(LuaL_CheckUData(L, 1, bytePtrFromString(LUA_FILEHANDLE)))
}

// isclosed reports whether the stream is closed.
func isclosed(p *LStream) bool { return p.Closef == nil }

// io_type is io.type.
func io_type(L *State) int {
	LuaL_CheckAny(L, 1)
	p := (*LStream)(LuaL_TestUData(L, 1, bytePtrFromString(LUA_FILEHANDLE)))
	if p == nil {
		LuaL_PushFail(L)
	} else if isclosed(p) {
		PushString(L, bytePtrFromString("closed file"))
	} else {
		PushString(L, bytePtrFromString("file"))
	}
	return 1
}

// f_tostring is the __tostring for files.
func f_tostring(L *State) int {
	p := tolstream(L)
	if isclosed(p) {
		PushString(L, bytePtrFromString("file (closed)"))
	} else {
		PushFString(L, bytePtrFromString("file (%p)"), unsafe.Pointer(p.F))
	}
	return 1
}

// tofile gets the *os.File from a stream, raising an error if closed.
func tofile(L *State) *os.File {
	p := tolstream(L)
	if isclosed(p) {
		LuaL_Error(L, bytePtrFromString("attempt to use a closed file"))
	}
	return p.F
}

// newprefile creates a closed file handle.
func newprefile(L *State) *LStream {
	p := (*LStream)(NewUserdataUV(L, uint64(unsafe.Sizeof(LStream{})), 0))
	p.Closef = nil
	LuaL_SetMetatable(L, bytePtrFromString(LUA_FILEHANDLE))
	return p
}

// aux_close closes a file handle.
func aux_close(L *State) int {
	p := tolstream(L)
	cf := p.Closef
	p.Closef = nil
	if cf != nil {
		return cf(L)
	}
	return 0
}

// f_close is file:close.
func f_close(L *State) int {
	tofile(L)
	return aux_close(L)
}

// io_close is io.close.
func io_close(L *State) int {
	if IsNone(L, 1) {
		GetField(L, LUA_REGISTRYINDEX, bytePtrFromString(IO_OUTPUT))
	}
	return f_close(L)
}

// f_gc is file __gc/__close.
func f_gc(L *State) int {
	p := tolstream(L)
	if !isclosed(p) && p.F != nil {
		aux_close(L)
	}
	return 0
}

// io_fclose is the close function for regular files.
func io_fclose(L *State) int {
	p := tolstream(L)
	var stat int
	if p.F != nil {
		err := p.F.Close()
		if err != nil {
			stat = 0
		} else {
			stat = 1
		}
	} else {
		stat = 1
	}
	return LuaL_FileResult(L, stat, nil)
}

// newfile creates an open file handle with the close function.
func newfile(L *State) *LStream {
	p := newprefile(L)
	p.F = nil
	p.Closef = io_fclose
	return p
}

// opencheck checks that a file opens correctly.
func opencheck(L *State, fname *byte, mode *byte) {
	p := newfile(L)
	p.F = osOpenMode(goString(fname), goString(mode))
	if p.F == nil {
		LuaL_Error(L, bytePtrFromString("cannot open file '%s'"), fname)
	}
	goValueRoot(unsafe.Pointer(p), p.F)
}

// osOpenMode converts Lua mode to Go open flags.
func osOpenMode(fname, mode string) *os.File {
	var flags int
	if strings.Contains(mode, "r") {
		if strings.Contains(mode, "+") {
			flags = os.O_RDWR
		} else {
			flags = os.O_RDONLY
		}
	} else if strings.Contains(mode, "w") {
		if strings.Contains(mode, "+") {
			flags = os.O_RDWR | os.O_CREATE | os.O_TRUNC
		} else {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}
	} else if strings.Contains(mode, "a") {
		if strings.Contains(mode, "+") {
			flags = os.O_RDWR | os.O_CREATE | os.O_APPEND
		} else {
			flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
		}
	}
	f, err := os.OpenFile(fname, flags, 0644)
	if err != nil {
		return nil
	}
	return f
}

// io_open is io.open.
func io_open(L *State) int {
	filename := LuaL_CheckString(L, 1)
	mode := LuaL_OptString(L, 2, bytePtrFromString("r"))
	p := newfile(L)
	if !l_checkmode(goString(mode)) {
		LuaL_ArgError(L, 2, bytePtrFromString("invalid mode"))
	}
	p.F = osOpenMode(goString(filename), goString(mode))
	if p.F == nil {
		return LuaL_FileResult(L, 0, filename)
	}
	goValueRoot(unsafe.Pointer(p), p.F)
	return 1
}

// l_checkmode checks a mode for fopen.
func l_checkmode(mode string) bool {
	if len(mode) == 0 {
		return false
	}
	if mode[0] != 'r' && mode[0] != 'w' && mode[0] != 'a' {
		return false
	}
	mode = mode[1:]
	if len(mode) > 0 && mode[0] == '+' {
		mode = mode[1:]
	}
	for i := 0; i < len(mode); i++ {
		if mode[i] != 'b' {
			return false
		}
	}
	return true
}

// io_popen is io.popen (not supported in Go port).
func io_popen(L *State) int {
	LuaL_Error(L, bytePtrFromString("'popen' not supported"))
	return 0
}

// io_tmpfile is io.tmpfile.
func io_tmpfile(L *State) int {
	p := newfile(L)
	f, err := os.CreateTemp("", "lua_")
	if err != nil {
		return LuaL_FileResult(L, 0, nil)
	}
	p.F = f
	goValueRoot(unsafe.Pointer(p), f)
	return 1
}

// getiofile gets a default file from the registry.
func getiofile(L *State, findex *byte) *os.File {
	var p *LStream
	GetField(L, LUA_REGISTRYINDEX, findex)
	p = (*LStream)(ToUserdata(L, -1))
	if isclosed(p) {
		// C: findex + IOPREF_LEN strips the "_IO_" prefix ("_IO_input" -> "input")
		name := goString(findex)
		if len(name) > 4 && name[:4] == "_IO_" {
			name = name[4:]
		}
		LuaL_Error(L, bytePtrFromString("default %s file is closed"), bytePtrFromString(name))
	}
	return p.F
}

// g_iofile implements io.input/io.output.
func g_iofile(L *State, f *byte, mode *byte) int {
	if !IsNoneOrNil(L, 1) {
		filename := ToLString(L, 1, nil)
		if filename != nil {
			opencheck(L, filename, mode)
		} else {
			tofile(L)
			PushValue(L, 1)
		}
		SetField(L, LUA_REGISTRYINDEX, f)
	}
	GetField(L, LUA_REGISTRYINDEX, f)
	return 1
}

// io_input is io.input.
func io_input(L *State) int {
	return g_iofile(L, bytePtrFromString(IO_INPUT), bytePtrFromString("r"))
}

// io_output is io.output.
func io_output(L *State) int {
	return g_iofile(L, bytePtrFromString(IO_OUTPUT), bytePtrFromString("w"))
}

// ---- Read functions ----------------------------------------------------------

// RN is the number-reading state.
type RN struct {
	F    *os.File
	C    int
	N    int
	Buff [L_MAXLENNUM + 1]byte
}

// nextc adds the current char to the buffer and reads the next.
func nextc(rn *RN) int {
	if rn.N >= L_MAXLENNUM {
		rn.Buff[0] = 0
		return 0
	}
	rn.Buff[rn.N] = byte(rn.C)
	rn.N++
	rn.C = readFileByte(rn.F)
	return 1
}

// test2 accepts current char if in set.
func test2(rn *RN, set *byte) int {
	if rn.C == int(byteAt(set, 0)) || rn.C == int(byteAt(set, 1)) {
		return nextc(rn)
	}
	return 0
}

// readdigits reads a sequence of digits.
func readdigits(rn *RN, hex bool) int {
	count := 0
	for (isDigit(byte(rn.C)) || (hex && isXDigit(byte(rn.C)))) && nextc(rn) != 0 {
		count++
	}
	return count
}

// readNumber reads a number from the file.
func readNumber(L *State, f *os.File) int {
	var rn RN
	count := 0
	hex := false
	rn.F = f
	rn.N = 0
	for {
		rn.C = readFileByte(f)
		if !isSpace(byte(rn.C)) {
			break
		}
	}
	test2(&rn, bytePtrFromString("-+"))
	if test2(&rn, bytePtrFromString("00")) != 0 {
		if test2(&rn, bytePtrFromString("xX")) != 0 {
			hex = true
		} else {
			count = 1
		}
	}
	count += readdigits(&rn, hex)
	if test2(&rn, bytePtrFromString("..")) != 0 {
		count += readdigits(&rn, hex)
	}
	if count > 0 && test2(&rn, bytePtrFromString(ifStr(hex, "pP", "eE"))) != 0 {
		test2(&rn, bytePtrFromString("-+"))
		readdigits(&rn, false)
	}
	unreadFileByte(f, rn.C)
	rn.Buff[rn.N] = 0
	s := string(rn.Buff[:rn.N])
	if StringToNumber(L, bytePtrFromString(s)) != 0 {
		return 1
	}
	PushNil(L)
	return 0
}

// ifStr returns a if cond else b.
func ifStr(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

// readFileByte reads one byte from a file. EOF (-1) means end of file or an
// OS error; ERR (-2) is used by the Go port to signal a real read error so
// gRead can return luaL_fileresult (C's ferror path).
func readFileByte(f *os.File) int {
	if f == nil {
		return EOF
	}
	var b [1]byte
	n, err := f.Read(b[:])
	if n == 0 && err != nil {
		if err == io.EOF {
			return EOF
		}
		return ERR
	}
	if n == 0 {
		return EOF
	}
	return int(b[0])
}

// unreadFileByte pushes a byte back.
func unreadFileByte(f *os.File, c int) {
	if c != EOF {
		// os.File doesn't support unread; emulate via seek -1.
		f.Seek(-1, 1)
	}
}

// test_eof tests whether the file is at EOF.
func test_eof(L *State, f *os.File) int {
	c := readFileByte(f)
	unreadFileByte(f, c)
	PushLString(L, bytePtrFromString(""), 0)
	return boolToInt(c != EOF)
}

// readLine reads a line.
func readLine(L *State, f *os.File, chop bool) int {
	var b LuaL_Buffer
	c := 0
	LuaL_BuffInit(L, &b)
	for {
		buff := LuaL_PrepBuffer(&b)
		i := 0
		for i < LUAL_BUFFERSIZE {
			c = readFileByte(f)
			if c == EOF || c == ERR || c == '\n' {
				break
			}
			setByteAt(buff, i, byte(c))
			i++
		}
		LuaL_AddSize(&b, uint64(i))
		if c == EOF || c == ERR || c == '\n' {
			break
		}
	}
	if !chop && c == '\n' {
		LuaL_AddChar(&b, '\n')
	}
	LuaL_PushResult(&b)
	if c == ERR {
		return ERR
	}
	return boolToInt(c == '\n' || RawLen(L, -1) > 0)
}

// readAll reads the rest of the file.
func readAll(L *State, f *os.File) {
	var b LuaL_Buffer
	LuaL_BuffInit(L, &b)
	for {
		p := LuaL_PrepBuffer(&b)
		n, _ := f.Read(unsafe.Slice(p, LUAL_BUFFERSIZE))
		LuaL_AddSize(&b, uint64(n))
		if n < LUAL_BUFFERSIZE {
			break
		}
	}
	LuaL_PushResult(&b)
}

// readChars reads n chars.
func readChars(L *State, f *os.File, n uint64) int {
	var b LuaL_Buffer
	var nr int
	LuaL_BuffInit(L, &b)
	p := LuaL_PrepBuffSize(&b, n)
	if n > 0 {
		read, _ := f.Read(unsafe.Slice(p, int(n)))
		nr = read
	}
	LuaL_AddSize(&b, uint64(nr))
	LuaL_PushResult(&b)
	return boolToInt(nr > 0)
}

// gRead is the generic read function.
func gRead(L *State, f *os.File, first int) int {
	nargs := GetTop(L) - 1
	n := 0
	success := 0
	if nargs == 0 {
		success = readLine(L, f, true)
		n = first + 1
	} else {
		LuaL_CheckStack(L, nargs+LUA_MINSTACK, bytePtrFromString("too many arguments"))
		success = 1
		for n = first; nargs > 0 && success != 0; n++ {
			nargs--
			if Type(L, n) == LUA_TNUMBER {
				l := uint64(LuaL_CheckInteger(L, n))
				if l == 0 {
					success = test_eof(L, f)
				} else {
					success = readChars(L, f, l)
				}
			} else {
				p := LuaL_CheckString(L, n)
				if byteAt(p, 0) == '*' {
					p = (*byte)(unsafe.Add(unsafe.Pointer(p), 1))
				}
				switch byteAt(p, 0) {
				case 'n':
					success = readNumber(L, f)
				case 'l':
					success = readLine(L, f, true)
				case 'L':
					success = readLine(L, f, false)
				case 'a':
					readAll(L, f)
					success = 1
				default:
					return LuaL_ArgError(L, n, bytePtrFromString("invalid format"))
				}
			}
		}
	}
	if success == 0 {
		Pop(L, 1)
		LuaL_PushFail(L)
	} else if success == ERR {
		// C: if (ferror(f)) return luaL_fileresult(L, 0, NULL);
		Pop(L, 1)
		return LuaL_FileResult(L, 0, nil)
	}
	return n - first
}

// io_read is io.read.
func io_read(L *State) int {
	return gRead(L, getiofile(L, bytePtrFromString(IO_INPUT)), 1)
}

// f_read is file:read.
func f_read(L *State) int {
	return gRead(L, tofile(L), 2)
}

// io_readline is the iterator for lines.
func io_readline(L *State) int {
	p := (*LStream)(ToUserdata(L, luaUpvalueIndex(1)))
	n := int(ToIntegerX(L, luaUpvalueIndex(2), nil))
	if isclosed(p) {
		return LuaL_Error(L, bytePtrFromString("file is already closed"))
	}
	SetTop(L, 1)
	LuaL_CheckStack(L, n, bytePtrFromString("too many arguments"))
	for i := 1; i <= n; i++ {
		PushValue(L, luaUpvalueIndex(3+i))
	}
	n2 := gRead(L, p.F, 2)
	if ToBoolean(L, -n2) != 0 {
		return n2
	}
	if n2 > 1 {
		return LuaL_Error(L, bytePtrFromString("%s"), ToLString(L, -n2+1, nil))
	}
	if ToBoolean(L, luaUpvalueIndex(3)) != 0 {
		SetTop(L, 0)
		PushValue(L, luaUpvalueIndex(1))
		aux_close(L)
	}
	return 0
}

// aux_lines pushes the lines iterator closure.
func aux_lines(L *State, toclose bool) {
	n := GetTop(L) - 1
	LuaL_ArgCheck(L, n <= 250, 252, bytePtrFromString("too many arguments"))
	PushValue(L, 1)
	PushInteger(L, Integer(n))
	PushBoolean(L, boolToInt(toclose))
	Rotate(L, 2, 3)
	PushCClosure(L, io_readline, 3+n)
}

// f_lines is file:lines.
func f_lines(L *State) int {
	tofile(L)
	aux_lines(L, false)
	return 1
}

// io_lines is io.lines.
func io_lines(L *State) int {
	toclose := false
	if IsNone(L, 1) {
		PushNil(L)
	}
	if IsNil(L, 1) {
		GetField(L, LUA_REGISTRYINDEX, bytePtrFromString(IO_INPUT))
		Replace(L, 1)
		tofile(L)
		toclose = false
	} else {
		filename := LuaL_CheckString(L, 1)
		opencheck(L, filename, bytePtrFromString("r"))
		Replace(L, 1)
		toclose = true
	}
	aux_lines(L, toclose)
	if toclose {
		PushNil(L)
		PushNil(L)
		PushValue(L, 1)
		return 4
	}
	return 1
}

// ---- Write -------------------------------------------------------------------

// gWrite writes arguments to a file.
func gWrite(L *State, f *os.File, arg int) int {
	nargs := GetTop(L) - arg
	totalbytes := 0
	for ; nargs > 0; nargs-- {
		var buff [LUA_N2SBUFFSZ]byte
		var s *byte
		var numbytes, len uint64
		var nb uint
		if Type(L, arg) == LUA_TNUMBER {
			nb = luaO_tostringbuff(index2value(L, arg), &buff[0])
			s = &buff[0]
			len = uint64(nb)
		} else {
			s = LuaL_CheckLString(L, arg, &len)
		}
		var n int
		if len > 0 {
			n, _ = f.Write(unsafe.Slice(s, int(len)))
		}
		numbytes = uint64(n)
		totalbytes += int(numbytes)
		if numbytes < len {
			nres := LuaL_FileResult(L, 0, nil)
			PushInteger(L, Integer(totalbytes))
			return nres + 1
		}
		arg++
	}
	// C: return 1 — the file handle is already on the stack top
	// (getiofile for io_write, PushValue(1) in f_write). No push here.
	return 1
}

// io_write is io.write.
func io_write(L *State) int {
	// C: return g_write(L, getiofile(L, IO_OUTPUT), 1);
	// No PushValue: g_write's first argument is stack index 1.
	return gWrite(L, getiofile(L, bytePtrFromString(IO_OUTPUT)), 1)
}

// f_write is file:write.
func f_write(L *State) int {
	f := tofile(L)
	PushValue(L, 1)
	return gWrite(L, f, 2)
}

// f_seek is file:seek.
func f_seek(L *State) int {
	modenames := []*byte{bytePtrFromString("set"), bytePtrFromString("cur"), bytePtrFromString("end"), nil}
	f := tofile(L)
	op := LuaL_CheckOption(L, 2, bytePtrFromString("cur"), modenames)
	p3 := LuaL_OptInteger(L, 3, 0)
	var whence int
	switch op {
	case 0:
		whence = 0
	case 1:
		whence = 1
	case 2:
		whence = 2
	}
	offset := int64(p3)
	newpos, err := f.Seek(offset, whence)
	if err != nil {
		return LuaL_FileResult(L, 0, nil)
	}
	// Standard streams are not seekable (C fseek fails on stdin/stdout/console
	// even when the underlying handle would move the cursor), so mimic that.
	if f == os.Stdin || f == os.Stdout || f == os.Stderr {
		return LuaL_FileResult(L, 0, nil)
	}
	PushInteger(L, Integer(newpos))
	return 1
}

// f_setvbuf is file:setvbuf (Go port: no-op success).
func f_setvbuf(L *State) int {
	modenames := []*byte{bytePtrFromString("no"), bytePtrFromString("full"), bytePtrFromString("line"), nil}
	tofile(L)
	LuaL_CheckOption(L, 2, nil, modenames)
	LuaL_OptInteger(L, 3, LUAL_BUFFERSIZE)
	return LuaL_FileResult(L, 1, nil)
}

// aux_flush is the flush helper.
func aux_flush(L *State, f *os.File) int {
	if f != nil {
		if err := f.Sync(); err != nil {
			// C: fflush failed -> push fail + errno message.
			LuaL_PushFail(L)
			PushString(L, bytePtrFromString(err.Error()))
			PushInteger(L, 0)
			return 3
		}
	}
	return LuaL_FileResult(L, 1, nil)
}

// f_flush is file:flush.
func f_flush(L *State) int {
	return aux_flush(L, tofile(L))
}

// io_flush is io.flush.
func io_flush(L *State) int {
	return aux_flush(L, getiofile(L, bytePtrFromString(IO_OUTPUT)))
}

var ioLib = []LuaL_Reg{
	{"close", io_close},
	{"flush", io_flush},
	{"input", io_input},
	{"lines", io_lines},
	{"open", io_open},
	{"output", io_output},
	{"popen", io_popen},
	{"read", io_read},
	{"tmpfile", io_tmpfile},
	{"type", io_type},
	{"write", io_write},
	{"", nil},
}

var fileMethods = []LuaL_Reg{
	{"read", f_read},
	{"write", f_write},
	{"lines", f_lines},
	{"flush", f_flush},
	{"seek", f_seek},
	{"close", f_close},
	{"setvbuf", f_setvbuf},
	{"", nil},
}

var fileMetaMethods = []LuaL_Reg{
	{"__index", nil},
	{"__gc", f_gc},
	{"__close", f_gc},
	{"__tostring", f_tostring},
	{"", nil},
}

// createmeta creates the file handle metatable.
func createmeta(L *State) {
	LuaL_NewMetatable(L, bytePtrFromString(LUA_FILEHANDLE))
	LuaL_SetFuncs(L, fileMetaMethods, 0)
	LuaL_NewLibTable(L, fileMethods)
	LuaL_SetFuncs(L, fileMethods, 0)
	SetField(L, -2, bytePtrFromString("__index"))
	Pop(L, 1)
}

// io_noclose is the no-close function for standard files.
func io_noclose(L *State) int {
	p := tolstream(L)
	p.Closef = io_noclose
	LuaL_PushFail(L)
	PushString(L, bytePtrFromString("cannot close standard file"))
	return 2
}

// createstdfile creates a standard file handle.
func createstdfile(L *State, f *os.File, k *byte, fname *byte) {
	p := newprefile(L)
	p.F = f
	goValueRoot(unsafe.Pointer(p), f) // root the Go *os.File held in the arena Udata
	p.Closef = io_noclose
	if k != nil {
		PushValue(L, -1)
		SetField(L, LUA_REGISTRYINDEX, k)
	}
	SetField(L, -2, fname)
}

// luaopen_io opens the io library.
func luaopen_io(L *State) int {
	LuaL_NewLib(L, ioLib)
	createmeta(L)
	createstdfile(L, os.Stdin, bytePtrFromString(IO_INPUT), bytePtrFromString("stdin"))
	createstdfile(L, os.Stdout, bytePtrFromString(IO_OUTPUT), bytePtrFromString("stdout"))
	createstdfile(L, os.Stderr, nil, bytePtrFromString("stderr"))
	return 1
}
