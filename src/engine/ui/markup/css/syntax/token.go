// Package syntax tokenizes and parses CSS text. All spans refer to byte offsets
// in the original UTF-8 source, including when CSS preprocessing changes a rune.
package syntax

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// ASCIILower folds the ASCII letters used for CSS keywords and element names.
func ASCIILower(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

type Kind uint8

const (
	EOF Kind = iota
	Whitespace
	Comment
	Ident
	Function
	AtKeyword
	Hash
	String
	BadString
	URL
	BadURL
	Number
	Percentage
	Dimension
	Delim
	Colon
	Semicolon
	Comma
	LeftParen
	RightParen
	LeftBracket
	RightBracket
	LeftBrace
	RightBrace
	CDO
	CDC
	UnicodeRange
)

type Span struct{ Start, End int }

type Diagnostic struct {
	Span    Span
	Message string
}

// Text is the decoded name, string, delimiter, URL or dimension unit. Raw keeps
// the exact authored spelling, including prefixes and quotes.
type Token struct {
	Range     *CodepointRange
	Kind      Kind
	Span      Span
	Raw, Text string
	Number    float64
	Integer   bool
	ID        bool
}

// CodepointRange is the inclusive interval of a unicode-range descriptor.
type CodepointRange struct{ First, Last rune }

type Tokenizer struct {
	base          int
	unicodeRanges bool
	source        string
	at            int
	Diagnostics   []Diagnostic
}

func NewTokenizer(source string) *Tokenizer { return &Tokenizer{source: source} }

const end = rune(-1)

func (l *Tokenizer) runeAt(i int) (rune, int) {
	if i >= len(l.source) {
		return end, 0
	}
	b := l.source[i]
	switch b {
	case '\r':
		if i+1 < len(l.source) && l.source[i+1] == '\n' {
			return '\n', 2
		}
		return '\n', 1
	case '\f':
		return '\n', 1
	case 0:
		return utf8.RuneError, 1
	}
	if b < utf8.RuneSelf {
		return rune(b), 1
	}
	return utf8.DecodeRuneInString(l.source[i:])
}

func (l *Tokenizer) peek(n int) rune {
	i := l.at
	for range n {
		_, w := l.runeAt(i)
		i += w
	}
	r, _ := l.runeAt(i)
	return r
}
func (l *Tokenizer) take() rune { r, n := l.runeAt(l.at); l.at += n; return r }
func space(r rune) bool         { return r == ' ' || r == '\t' || r == '\n' }
func digit(r rune) bool         { return r >= '0' && r <= '9' }
func letter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r >= 0x80 && nonASCIIIdent(r)
}

// CSS Syntax uses the non-ASCII ranges shared by HTML custom element names.
func nonASCIIIdent(r rune) bool {
	switch {
	case r == 0xb7, r >= 0xc0 && r <= 0xd6, r >= 0xd8 && r <= 0xf6, r >= 0xf8 && r <= 0x37d,
		r >= 0x37f && r <= 0x1fff, r == 0x200c || r == 0x200d, r == 0x203f || r == 0x2040,
		r >= 0x2070 && r <= 0x218f, r >= 0x2c00 && r <= 0x2fef, r >= 0x3001 && r <= 0xd7ff,
		r >= 0xf900 && r <= 0xfdcf, r >= 0xfdf0 && r <= 0xfffd, r >= 0x10000:
		return true
	}
	return false
}
func nameChar(r rune) bool  { return letter(r) || digit(r) || r == '-' }
func escape(a, b rune) bool { return a == '\\' && b != '\n' }
func startsIdent(a, b, c rune) bool {
	return letter(a) || escape(a, b) || a == '-' && (letter(b) || b == '-' || escape(b, c))
}
func startsNumber(a, b, c rune) bool {
	if a == '+' || a == '-' {
		return digit(b) || b == '.' && digit(c)
	}
	return digit(a) || a == '.' && digit(b)
}
func hex(r rune) int {
	switch {
	case digit(r):
		return int(r - '0')
	case r >= 'a' && r <= 'f':
		return int(r-'a') + 10
	case r >= 'A' && r <= 'F':
		return int(r-'A') + 10
	}
	return -1
}
func (l *Tokenizer) escaped() rune {
	r := l.take()
	if h := hex(r); h >= 0 {
		for i := 1; i < 6 && hex(l.peek(0)) >= 0; i++ {
			h = h*16 + hex(l.take())
		}
		if space(l.peek(0)) {
			l.take()
		}
		r = rune(h)
		if r == 0 || !utf8.ValidRune(r) {
			return utf8.RuneError
		}
	}
	if r == end {
		l.problem(l.at-1, "escape at end of input")
		return utf8.RuneError
	}
	return r
}
func (l *Tokenizer) name() string {
	start := l.at
	for l.at < len(l.source) {
		b := l.source[l.at]
		if b >= 128 || b == 0 || b == '\\' {
			break
		}
		if !nameChar(rune(b)) {
			return l.source[start:l.at]
		}
		l.at++
	}
	if l.at == len(l.source) {
		return l.source[start:l.at]
	}
	var out strings.Builder
	out.WriteString(l.source[start:l.at])
	for {
		r := l.peek(0)
		if nameChar(r) {
			out.WriteRune(l.take())
		} else if escape(r, l.peek(1)) {
			l.take()
			out.WriteRune(l.escaped())
		} else {
			break
		}
	}
	return out.String()
}
func (l *Tokenizer) problem(start int, msg string) {
	l.Diagnostics = append(l.Diagnostics, Diagnostic{Span{start + l.base, l.at + l.base}, msg})
}
func (l *Tokenizer) stringToken(t *Token, quote rune) {
	t.Kind = String
	var b strings.Builder
	for {
		r := l.peek(0)
		if r == end {
			l.problem(t.Span.Start, "unterminated string")
			break
		}
		if r == '\n' {
			t.Kind = BadString
			l.problem(t.Span.Start, "newline in string")
			break
		}
		l.take()
		if r == quote {
			break
		}
		if r == '\\' {
			switch l.peek(0) {
			case end:
				continue
			case '\n':
				l.take()
				continue
			}
			r = l.escaped()
		}
		b.WriteRune(r)
	}
	t.Text = b.String()
}
func (l *Tokenizer) url(t *Token) {
	t.Kind = URL
	for space(l.peek(0)) {
		l.take()
	}
	var b strings.Builder
	for {
		r := l.peek(0)
		switch {
		case r == ')':
			l.take()
			t.Text = b.String()
			return
		case r == end:
			l.problem(t.Span.Start, "unterminated URL")
			t.Text = b.String()
			return
		case space(r):
			for space(l.peek(0)) {
				l.take()
			}
			if l.peek(0) == ')' || l.peek(0) == end {
				continue
			}
		case escape(r, l.peek(1)):
			l.take()
			b.WriteRune(l.escaped())
			continue
		case r != '\\' && r != '"' && r != '\'' && r != '(' && r >= 0x20 && r != 0x7f:
			b.WriteRune(l.take())
			continue
		}
		t.Kind = BadURL
		t.Text = ""
		for l.peek(0) != end {
			r = l.take()
			if r == ')' {
				break
			}
			if escape(r, l.peek(0)) {
				l.escaped()
			}
		}
		l.problem(t.Span.Start, "invalid URL")
		return
	}
}
func (l *Tokenizer) number(t *Token) {
	start := l.at
	t.Kind = Number
	t.Integer = true
	if r := l.peek(0); r == '+' || r == '-' {
		l.take()
	}
	for digit(l.peek(0)) {
		l.take()
	}
	if l.peek(0) == '.' && digit(l.peek(1)) {
		t.Integer = false
		l.take()
		for digit(l.peek(0)) {
			l.take()
		}
	}
	a, b, c := l.peek(0), l.peek(1), l.peek(2)
	if (a == 'e' || a == 'E') && (digit(b) || (b == '+' || b == '-') && digit(c)) {
		t.Integer = false
		l.take()
		if b == '+' || b == '-' {
			l.take()
		}
		for digit(l.peek(0)) {
			l.take()
		}
	}
	t.Number, _ = strconv.ParseFloat(l.source[start:l.at], 64)
	if startsIdent(l.peek(0), l.peek(1), l.peek(2)) {
		t.Kind = Dimension
		t.Text = l.name()
	} else if l.peek(0) == '%' {
		l.take()
		t.Kind = Percentage
	}
}

func (l *Tokenizer) codepointRange() *CodepointRange {
	l.at += 2 // U+
	n := 0
	var first rune
	for n < 6 && hex(l.peek(0)) >= 0 {
		first = first*16 + rune(hex(l.take()))
		n++
	}
	last := first
	if n < 6 && l.peek(0) == '?' {
		for n < 6 && l.peek(0) == '?' {
			l.take()
			first *= 16
			last = last*16 + 15
			n++
		}
	} else if l.peek(0) == '-' && hex(l.peek(1)) >= 0 {
		l.take()
		last = 0
		for n := 0; n < 6 && hex(l.peek(0)) >= 0; n++ {
			last = last*16 + rune(hex(l.take()))
		}
	}
	return &CodepointRange{first, last}
}

// Next consumes one token. Comments are returned as trivia for source editors.
func (l *Tokenizer) Next() Token {
	start := l.at
	t := Token{Span: Span{Start: start}}
	a, b, c := l.peek(0), l.peek(1), l.peek(2)
	switch {
	case a == end:
		t.Kind = EOF
	case space(a):
		t.Kind = Whitespace
		for space(l.peek(0)) {
			l.take()
		}
	case a == '/' && b == '*':
		t.Kind = Comment
		l.at += 2
		if i := strings.Index(l.source[l.at:], "*/"); i >= 0 {
			l.at += i + 2
		} else {
			l.at = len(l.source)
			l.problem(start, "unterminated comment")
		}
	case a == '\'' || a == '"':
		l.take()
		l.stringToken(&t, a)
	case strings.HasPrefix(l.source[start:], "<!--"):
		l.at += 4
		t.Kind = CDO
	case strings.HasPrefix(l.source[start:], "-->"):
		l.at += 3
		t.Kind = CDC
	case l.unicodeRanges && (a == 'u' || a == 'U') && b == '+' && (hex(c) >= 0 || c == '?'):
		t.Kind = UnicodeRange
		t.Range = l.codepointRange()
	case startsNumber(a, b, c):
		l.number(&t)
	case startsIdent(a, b, c):
		t.Kind = Ident
		t.Text = l.name()
		if l.peek(0) == '(' {
			l.take()
			t.Kind = Function
			if strings.EqualFold(t.Text, "url") {
				after := l.at
				for space(l.peek(0)) {
					l.take()
				}
				r := l.peek(0)
				l.at = after
				if r != '\'' && r != '"' {
					l.url(&t)
				}
			}
		}
	case a == '#' && (nameChar(b) || escape(b, c)):
		t.ID = startsIdent(b, c, l.peek(3))
		l.take()
		t.Kind = Hash
		t.Text = l.name()
	case a == '@' && startsIdent(b, c, l.peek(3)):
		l.take()
		t.Kind = AtKeyword
		t.Text = l.name()
	default:
		l.take()
		switch a {
		case ':':
			t.Kind = Colon
		case ';':
			t.Kind = Semicolon
		case ',':
			t.Kind = Comma
		case '(':
			t.Kind = LeftParen
		case ')':
			t.Kind = RightParen
		case '[':
			t.Kind = LeftBracket
		case ']':
			t.Kind = RightBracket
		case '{':
			t.Kind = LeftBrace
		case '}':
			t.Kind = RightBrace
		default:
			t.Kind = Delim
			t.Text = string(a)
			if a == '\\' {
				l.problem(start, "invalid escape")
			}
		}
	}
	t.Span.Start += l.base
	t.Span.End = l.at + l.base
	t.Raw = l.source[start:l.at]
	return t
}

func Tokenize(source string) ([]Token, []Diagnostic) {
	l := NewTokenizer(source)
	var tokens []Token
	for {
		t := l.Next()
		if t.Kind == EOF {
			return tokens, l.Diagnostics
		}
		tokens = append(tokens, t)
	}
}
