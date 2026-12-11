// LuaPort: resources/lua-5.5.1/src/llex.h + llex.c
//
// 1:1 port of the Lua 5.5.1 lexical analyzer: token constants, LexState,
// and the scanner (luaX_init/setinput/next/lookahead/newstring/syntaxerror/
// token2str + llex machinery).
//
// See PORTING.md for the porting plan and conventions.

package lua

import (
	"unsafe"
)

const FIRST_RESERVED = 255 + 1 // UCHAR_MAX + 1

const LUA_ENV = "_ENV"

// Reserved words (ORDER RESERVED).
const (
	TK_AND = FIRST_RESERVED + iota
	TK_BREAK
	TK_DO
	TK_ELSE
	TK_ELSEIF
	TK_END
	TK_FALSE
	TK_FOR
	TK_FUNCTION
	TK_GLOBAL
	TK_GOTO
	TK_IF
	TK_IN
	TK_LOCAL
	TK_NIL
	TK_NOT
	TK_OR
	TK_REPEAT
	TK_RETURN
	TK_THEN
	TK_TRUE
	TK_UNTIL
	TK_WHILE
	// other terminal symbols
	TK_IDIV
	TK_CONCAT
	TK_DOTS
	TK_EQ
	TK_GE
	TK_LE
	TK_NE
	TK_SHL
	TK_SHR
	TK_DBCOLON
	TK_EOS
	TK_FLT
	TK_INT
	TK_NAME
	TK_STRING
)

const NUM_RESERVED = int(TK_WHILE-FIRST_RESERVED) + 1

// luaX_tokens is ORDER RESERVED.
var luaX_tokens = [...]string{
	"and", "break", "do", "else", "elseif",
	"end", "false", "for", "function", "global", "goto", "if",
	"in", "local", "nil", "not", "or", "repeat",
	"return", "then", "true", "until", "while",
	"//", "..", "...", "==", ">=", "<=", "~=",
	"<<", ">>", "::", "<eof>",
	"<number>", "<integer>", "<name>", "<string>",
}

// SemInfo is the semantics information of a token.
type SemInfo struct {
	R  Number
	I  Integer
	Ts *TString
}

// Token is a token plus its semantics.
type Token struct {
	Token   int
	Seminfo SemInfo
}

// LexState is the state of the scanner plus the state of the parser.
type LexState struct {
	tokens     *[]SourceToken
	Current    int
	Linenumber int
	Lastline   int
	T          Token
	Lookahead  Token
	Fs         *FuncState
	L          *State
	Z          *ZIO
	Buff       *Mbuffer
	H          *Table
	Dyd        *Dyndata
	Source     *TString
	Envn       *TString
	Brkn       *TString
	Glbn       *TString
}

const LUA_MINBUFFER = 32

func currIsNewline(ls *LexState) bool { return ls.Current == '\n' || ls.Current == '\r' }

// next advances to the next character (C macro).
func next(ls *LexState) { ls.Current = zgetc(ls.Z) }

// save appends the current character to the token buffer.
func save(ls *LexState, c int) {
	b := ls.Buff
	if luaZ_bufflen(b)+1 > luaZ_sizebuffer(b) {
		newsize := luaZ_sizebuffer(b)
		if newsize >= (MAX_SIZE / 3 * 2) {
			lexerror(ls, bytePtrFromString("lexical element too long"), 0)
		}
		newsize += newsize >> 1
		luaZ_resizebuffer(ls.L, b, newsize)
	}
	*luaZBuffIndex(b, luaZ_bufflen(b)) = lu_byte(c)
	b.N++
}

// save_and_next saves and advances (C macro).
func save_and_next(ls *LexState) {
	save(ls, ls.Current)
	next(ls)
}

// luaX_init initializes the lexer (reserved words + _ENV).
func luaX_init(L *State) {
	e := luaS_newliteral(L, LUA_ENV)
	luaC_fix(L, obj2gco(&e.GCObject))
	for i := 0; i < NUM_RESERVED; i++ {
		ts := luaS_new(L, bytePtrFromString(luaX_tokens[i]))
		luaC_fix(L, obj2gco(&ts.GCObject))
		ts.Extra = lu_byte(i + 1)
	}
}

// luaX_token2str returns a printable form of a token.
func luaX_token2str(ls *LexState, token int) *byte {
	if token < FIRST_RESERVED {
		if lisprint(token) {
			return luaO_pushfstring(ls.L, bytePtrFromString("'%c'"), token)
		}
		return luaO_pushfstring(ls.L, bytePtrFromString("'<\\%d>'"), token)
	}
	s := luaX_tokens[token-FIRST_RESERVED]
	if token < TK_EOS {
		return luaO_pushfstring(ls.L, bytePtrFromString("'%s'"), bytePtrFromString(s))
	}
	return bytePtrFromString(s)
}

// txtToken returns the text of the current token for error messages.
func txtToken(ls *LexState, token int) *byte {
	switch token {
	case TK_NAME, TK_STRING, TK_FLT, TK_INT:
		save(ls, '\000')
		return luaO_pushfstring(ls.L, bytePtrFromString("'%s'"), luaZ_buffer(ls.Buff))
	default:
		return luaX_token2str(ls, token)
	}
}

// lexerror is the l_noret lexer error.
func lexerror(ls *LexState, msg *byte, token int) {
	msg = luaG_addinfo(ls.L, msg, ls.Source, ls.Linenumber)
	if token != 0 {
		luaO_pushfstring(ls.L, bytePtrFromString("%s near %s"), msg, txtToken(ls, token))
	}
	luaD_throw(ls.L, LUA_ERRSYNTAX)
}

// luaX_syntaxerror raises a syntax error with the current token.
func luaX_syntaxerror(ls *LexState, msg *byte) {
	lexerror(ls, msg, ls.T.Token)
}

// anchorstr anchors a string in the scanner's table.
func anchorstr(ls *LexState, ts *TString) *TString {
	L := ls.L
	var oldts TValue
	tag := luaH_getstr(ls.H, ts, &oldts)
	if !tagisempty(tag) {
		return tsvalue(&oldts)
	}
	stv := s2v(L.Top.P)
	L.Top.P = stackAdvance(L.Top.P, 1)
	setsvalue(L, stv, ts)
	luaH_set(L, ls.H, stv, stv)
	luaC_checkGC(L)
	L.Top.P = stackAdvance(L.Top.P, -1)
	return ts
}

// luaX_newstring creates a string and anchors it in the scanner table.
func luaX_newstring(ls *LexState, str *byte, l uint64) *TString {
	return anchorstr(ls, luaS_newlstr(ls.L, str, l))
}

// inclinenumber increments the line number and skips newline sequences.
func inclinenumber(ls *LexState) {
	old := ls.Current
	lua_assert(currIsNewline(ls))
	next(ls)
	if currIsNewline(ls) && ls.Current != old {
		next(ls)
	}
	ls.Linenumber++
	if ls.Linenumber >= 2147483647 {
		lexerror(ls, bytePtrFromString("chunk has too many lines"), 0)
	}
}

// luaX_setinput initializes the lexer input.
func luaX_setinput(L *State, ls *LexState, z *ZIO, source *TString, firstchar int) {
	ls.T.Token = 0
	ls.L = L
	ls.Current = firstchar
	ls.Lookahead.Token = TK_EOS
	ls.Z = z
	ls.Fs = nil
	ls.Linenumber = 1
	ls.Lastline = 1
	ls.Source = source
	ls.Envn = luaS_newliteral(L, LUA_ENV)
	ls.Brkn = luaS_newliteral(L, "break")
	if LuaTestCompatGlobal {
		ls.Glbn = luaS_newliteral(L, "global")
		ls.Glbn.Extra = 0
	}
	luaZ_resizebuffer(L, ls.Buff, LUA_MINBUFFER)
}

// check_next1 checks a single next char.
func check_next1(ls *LexState, c int) int {
	if ls.Current == c {
		next(ls)
		return 1
	}
	return 0
}

// check_next2 checks whether current is in set (two chars) and saves it.
func check_next2(ls *LexState, set string) int {
	lua_assert(len(set) == 2)
	if ls.Current == int(set[0]) || ls.Current == int(set[1]) {
		save_and_next(ls)
		return 1
	}
	return 0
}

// read_numeral reads a numeric literal.
func read_numeral(ls *LexState, seminfo *SemInfo) int {
	var obj TValue
	expo := "Ee"
	first := ls.Current
	lua_assert(lisdigit(ls.Current))
	save_and_next(ls)
	if first == '0' && check_next2(ls, "xX") != 0 {
		expo = "Pp"
	}
	for {
		if check_next2(ls, expo) != 0 {
			check_next2(ls, "-+")
		} else if lisxdigit(ls.Current) || ls.Current == '.' {
			save_and_next(ls)
		} else {
			break
		}
	}
	if lislalpha(ls.Current) {
		save_and_next(ls)
	}
	save(ls, '\000')
	if luaO_str2num(luaZ_buffer(ls.Buff), &obj) == 0 {
		lexerror(ls, bytePtrFromString("malformed number"), TK_FLT)
	}
	if ttisinteger(&obj) {
		seminfo.I = ivalue(&obj)
		return TK_INT
	}
	lua_assert(ttisfloat(&obj))
	seminfo.R = fltvalue(&obj)
	return TK_FLT
}

// skip_sep reads '[=*[' or ']=*]'.
func skip_sep(ls *LexState) uint64 {
	count := uint64(0)
	s := ls.Current
	lua_assert(s == '[' || s == ']')
	save_and_next(ls)
	for ls.Current == '=' {
		save_and_next(ls)
		count++
	}
	if ls.Current == s {
		return count + 2
	}
	if count == 0 {
		return 1
	}
	return 0
}

// read_long_string reads a long string (or comment).
func read_long_string(ls *LexState, seminfo *SemInfo, sep uint64) {
	line := ls.Linenumber
	save_and_next(ls) // skip 2nd '['
	if currIsNewline(ls) {
		inclinenumber(ls)
	}
	for {
		switch ls.Current {
		case EOZ:
			what := bytePtrFromString("string")
			if seminfo == nil {
				what = bytePtrFromString("comment")
			}
			msg := luaO_pushfstring(ls.L, bytePtrFromString("unfinished long %s (starting at line %d)"), what, line)
			lexerror(ls, msg, TK_EOS)
		case ']':
			if skip_sep(ls) == sep {
				save_and_next(ls)
				goto endloop
			}
		case '\n', '\r':
			save(ls, '\n')
			inclinenumber(ls)
			if seminfo == nil {
				luaZ_resetbuffer(ls.Buff)
			}
		default:
			if seminfo != nil {
				save_and_next(ls)
			} else {
				next(ls)
			}
		}
	}
endloop:
	if seminfo != nil {
		seminfo.Ts = luaX_newstring(ls, (*byte)(unsafe.Add(unsafe.Pointer(luaZ_buffer(ls.Buff)), sep)), luaZ_bufflen(ls.Buff)-2*sep)
	}
}

// esccheck checks an escape sequence.
func esccheck(ls *LexState, c int, msg *byte) {
	if c == 0 {
		if ls.Current != EOZ {
			save_and_next(ls)
		}
		lexerror(ls, msg, TK_STRING)
	}
}

// gethexa reads a hex digit.
func gethexa(ls *LexState) int {
	save_and_next(ls)
	esccheck(ls, boolToInt(lisxdigit(ls.Current)), bytePtrFromString("hexadecimal digit expected"))
	return int(luaO_hexavalue(ls.Current))
}

// readhexaesc reads a hexadecimal escape.
func readhexaesc(ls *LexState) int {
	r := gethexa(ls)
	r = (r << 4) + gethexa(ls)
	luaZ_buffremove(ls.Buff, 2)
	return r
}

// readutf8esc reads a UTF-8 escape.
func readutf8esc(ls *LexState) l_uint32 {
	var r l_uint32
	i := 4
	save_and_next(ls) // skip 'u'
	esccheck(ls, boolToInt(ls.Current == '{'), bytePtrFromString("missing '{'"))
	r = l_uint32(gethexa(ls))
	for {
		save_and_next(ls)
		if !lisxdigit(ls.Current) {
			break
		}
		i++
		esccheck(ls, boolToInt(r <= (0x7FFFFFFF>>4)), bytePtrFromString("UTF-8 value too large"))
		r = (r << 4) + l_uint32(luaO_hexavalue(ls.Current))
	}
	esccheck(ls, boolToInt(ls.Current == '}'), bytePtrFromString("missing '}'"))
	next(ls) // skip '}'
	luaZ_buffremove(ls.Buff, uint64(i))
	return r
}

// utf8esc writes a UTF-8 escape into the buffer.
func utf8esc(ls *LexState) {
	var buff [UTF8BUFFSZ]byte
	n := luaO_utf8esc((*byte)(unsafe.Pointer(&buff[0])), readutf8esc(ls))
	for ; n > 0; n-- {
		save(ls, int(buff[UTF8BUFFSZ-n]))
	}
}

// readdecesc reads a decimal escape.
func readdecesc(ls *LexState) int {
	var i int
	r := 0
	for i = 0; i < 3 && lisdigit(ls.Current); i++ {
		r = 10*r + ls.Current - '0'
		save_and_next(ls)
	}
	esccheck(ls, boolToInt(r <= 255), bytePtrFromString("decimal escape too large"))
	luaZ_buffremove(ls.Buff, uint64(i))
	return r
}

// read_string reads a short string literal.
func read_string(ls *LexState, del int, seminfo *SemInfo) {
	save_and_next(ls) // keep delimiter (for error messages)
	for ls.Current != del {
		switch ls.Current {
		case EOZ:
			lexerror(ls, bytePtrFromString("unfinished string"), TK_EOS)
		case '\n', '\r':
			lexerror(ls, bytePtrFromString("unfinished string"), TK_STRING)
		case '\\':
			var c int
			save_and_next(ls) // keep '\\' for error messages
			switch ls.Current {
			case 'a':
				c = '\a'
				goto read_save
			case 'b':
				c = '\b'
				goto read_save
			case 'f':
				c = '\f'
				goto read_save
			case 'n':
				c = '\n'
				goto read_save
			case 'r':
				c = '\r'
				goto read_save
			case 't':
				c = '\t'
				goto read_save
			case 'v':
				c = '\v'
				goto read_save
			case 'x':
				c = readhexaesc(ls)
				goto read_save
			case 'u':
				utf8esc(ls)
				goto no_save
			case '\n', '\r':
				inclinenumber(ls)
				c = '\n'
				goto only_save
			case '\\', '"', '\'':
				c = ls.Current
				goto read_save
			case EOZ:
				goto no_save // will raise an error next loop
			case 'z':
				luaZ_buffremove(ls.Buff, 1) // remove '\\'
				next(ls)                    // skip the 'z'
				for lisspace(ls.Current) {
					if currIsNewline(ls) {
						inclinenumber(ls)
					} else {
						next(ls)
					}
				}
				goto no_save
			default:
				esccheck(ls, boolToInt(lisdigit(ls.Current)), bytePtrFromString("invalid escape sequence"))
				c = readdecesc(ls) // digital escape '\ddd'
				goto only_save
			}
		read_save:
			next(ls)
			// go through
		only_save:
			luaZ_buffremove(ls.Buff, 1) // remove '\\'
			save(ls, c)
			// go through
		no_save:
			break
		default:
			save_and_next(ls)
		}
	}
	save_and_next(ls) // skip delimiter
	seminfo.Ts = luaX_newstring(ls, (*byte)(unsafe.Add(unsafe.Pointer(luaZ_buffer(ls.Buff)), 1)), luaZ_bufflen(ls.Buff)-2)
}

// llex is the main scanner.
func llex(ls *LexState, seminfo *SemInfo) int {
	luaZ_resetbuffer(ls.Buff)
	for {
		switch ls.Current {
		case '\n', '\r':
			inclinenumber(ls)
		case ' ', '\f', '\t', '\v':
			next(ls)
		case '-':
			next(ls)
			if ls.Current != '-' {
				return '-'
			}
			next(ls)
			if ls.Current == '[' {
				sep := skip_sep(ls)
				luaZ_resetbuffer(ls.Buff)
				if sep >= 2 {
					read_long_string(ls, nil, sep)
					luaZ_resetbuffer(ls.Buff)
					break
				}
			}
			for !currIsNewline(ls) && ls.Current != EOZ {
				next(ls)
			}
		case '[':
			sep := skip_sep(ls)
			if sep >= 2 {
				read_long_string(ls, seminfo, sep)
				return TK_STRING
			}
			if sep == 0 {
				lexerror(ls, bytePtrFromString("invalid long string delimiter"), TK_STRING)
			}
			return '['
		case '=':
			next(ls)
			if check_next1(ls, '=') != 0 {
				return TK_EQ
			}
			return '='
		case '<':
			next(ls)
			if check_next1(ls, '=') != 0 {
				return TK_LE
			}
			if check_next1(ls, '<') != 0 {
				return TK_SHL
			}
			return '<'
		case '>':
			next(ls)
			if check_next1(ls, '=') != 0 {
				return TK_GE
			}
			if check_next1(ls, '>') != 0 {
				return TK_SHR
			}
			return '>'
		case '/':
			next(ls)
			if check_next1(ls, '/') != 0 {
				return TK_IDIV
			}
			return '/'
		case '~':
			next(ls)
			if check_next1(ls, '=') != 0 {
				return TK_NE
			}
			return '~'
		case ':':
			next(ls)
			if check_next1(ls, ':') != 0 {
				return TK_DBCOLON
			}
			return ':'
		case '"', '\'':
			read_string(ls, ls.Current, seminfo)
			return TK_STRING
		case '.':
			save_and_next(ls)
			if check_next1(ls, '.') != 0 {
				if check_next1(ls, '.') != 0 {
					return TK_DOTS
				}
				return TK_CONCAT
			}
			if !lisdigit(ls.Current) {
				return '.'
			}
			return read_numeral(ls, seminfo)
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			return read_numeral(ls, seminfo)
		case EOZ:
			return TK_EOS
		default:
			if lislalpha(ls.Current) {
				var ts *TString
				for {
					save_and_next(ls)
					if !lislalnum(ls.Current) {
						break
					}
				}
				ts = luaS_newlstr(ls.L, luaZ_buffer(ls.Buff), luaZ_bufflen(ls.Buff))
				if isreserved(ts) {
					return int(ts.Extra) - 1 + FIRST_RESERVED
				}
				seminfo.Ts = anchorstr(ls, ts)
				return TK_NAME
			}
			c := ls.Current
			next(ls)
			return c
		}
	}
}

// isreserved tests whether a string is a reserved word (llex: moved to lstring.go
// to avoid redeclaration; lstring.go defines the canonical one).

// luaX_next advances to the next token.
func luaX_next(ls *LexState) {
	ls.Lastline = ls.Linenumber
	if ls.Lookahead.Token != TK_EOS {
		ls.T = ls.Lookahead
		ls.Lookahead.Token = TK_EOS
	} else {
		ls.T.Token = llex(ls, &ls.T.Seminfo)
	}
	if ls.tokens != nil {
		t := SourceToken{Kind: ls.T.Token, Line: ls.Linenumber}
		switch t.Kind {
		case TK_NAME, TK_STRING:
			s := ls.T.Seminfo.Ts
			t.Text = string(unsafe.Slice(getstr(s), tsslen(s)))
		case TK_INT:
			t.Integer = ls.T.Seminfo.I
		case TK_FLT:
			t.Number = ls.T.Seminfo.R
		}
		*ls.tokens = append(*ls.tokens, t)
	}
}

// luaX_lookahead returns the look-ahead token.
func luaX_lookahead(ls *LexState) int {
	lua_assert(ls.Lookahead.Token == TK_EOS)
	ls.Lookahead.Token = llex(ls, &ls.Lookahead.Seminfo)
	return ls.Lookahead.Token
}
