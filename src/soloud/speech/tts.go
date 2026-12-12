package speech

// This file corresponds to src/audiosource/speech/tts.cpp +
// tts.h (SoLoud 20200207).
//
// Port notes:
//   - The C++ Rule arrays use NULL pointers for two distinct purposes: the
//     {Anything, 0, Anything, Silent} sentinel row that terminates each
//     table, and (only there) the match field. Empty strings ("", the
//     Anything/Silent context) are meaningful and must not be confused with
//     NULL, so Go rules carry an `end` flag for the sentinel instead of a
//     nil pointer.
//   - The xlate_ordinal function and its Ordinals/Ord_twenties tables are
//     inside #if 0 in the C++ and have no Go counterpart.
//   - XlateString operates on a NUL-terminated copy of the input so the
//     C-style s[1] lookahead reads stay in bounds; the cursor never passes
//     the NUL, exactly like the C pointer arithmetic.
//   - The fprintf(stderr, ...) diagnostics in find_rule/leftmatch/
//     rightmatch are dropped (the C++ prints and continues).

import "strings"

// asciiNames mirrors the ASCII[] table (index & 0x7F of the character).
var asciiNames = [128]string{
	"null", "", "", "",
	"", "", "", "",
	"", "", "", "",
	"", "", "", "",
	"", "", "", "",
	"", "", "", "",
	"", "", "", "",
	"", "", "", "",
	"space", "exclamation mark", "double quote", "hash",
	"dollar", "percent", "ampersand", "quote",
	"open parenthesis", "close parenthesis", "asterisk", "plus",
	"comma", "minus", "full stop", "slash",
	"zero", "one", "two", "three",
	"four", "five", "six", "seven",
	"eight", "nine", "colon", "semi colon",
	"less than", "equals", "greater than", "question mark",
	// ALPHA_IN_DICT is not defined in the C++:
	"at", "ay", "bee", "see",
	"dee", "e", "eff", "gee",
	"aych", "i", "jay", "kay",
	"ell", "em", "en", "ohe",
	"pee", "kju", "are", "es",
	"tee", "you", "vee", "double you",
	"eks", "why", "zed", "open bracket",
	"back slash", "close bracket", "circumflex", "underscore",
	"back quote", "ay", "bee", "see",
	"dee", "e", "eff", "gee",
	"aych", "i", "jay", "kay",
	"ell", "em", "en", "ohe",
	"pee", "kju", "are", "es",
	"tee", "you", "vee", "double you",
	"eks", "why", "zed", "open brace",
	"vertical bar", "close brace", "tilde", "delete",
}

/* Context definitions */

// anything mirrors Anything: no context requirement.
const anything = ""

// nothing mirrors Nothing: context is beginning or end of word.
const nothing = " "

// silent mirrors Silent: no phonemes.
const silent = ""

const (
	leftPart  = 0
	matchPart = 1
	rightPart = 2
	outPart   = 3
)

// Rule mirrors `typedef const char *Rule[4]`. The end flag marks the
// {Anything, 0, Anything, Silent} sentinel row (match == NULL in C++).
type Rule struct {
	left  string
	match string
	right string
	out   string
	end   bool
}

// sentinelRule mirrors {Anything, 0, Anything, Silent}.
var sentinelRule = Rule{end: true}

// rl builds a non-sentinel Rule row (the C++ 4-pointer literal).
func rl(left, match, right, out string) Rule {
	return Rule{left: left, match: match, right: right, out: out}
}

/*0 = Punctuation */
/*
**      LEFT_PART       MATCH_PART      RIGHT_PART      OUT_PART
 */

var punctRules = []Rule{
	rl(anything, " ", anything, " "),
	rl(anything, "-", anything, ""),
	rl(".", "'S", anything, "z"),
	rl("#:.E", "'S", anything, "z"),
	rl("#", "'S", anything, "z"),
	rl(anything, "'", anything, ""),
	rl(anything, ",", anything, " "),
	rl(anything, ".", anything, " "),
	rl(anything, "?", anything, " "),
	rl(anything, "!", anything, " "),
	sentinelRule,
}

var aRules = []Rule{
	rl(anything, "A", nothing, "@"),
	rl(nothing, "ARE", nothing, "0r"),
	rl(nothing, "AR", "O", "@r"),
	rl(anything, "AR", "#", "er"),
	rl("^", "AS", "#", "eIs"),
	rl(anything, "A", "WA", "@"),
	rl(anything, "AW", anything, "O"),
	rl(" :", "ANY", anything, "eni"),
	rl(anything, "A", "^+#", "eI"),
	rl("#:", "ALLY", anything, "@li"),
	rl(nothing, "AL", "#", "@l"),
	rl(anything, "AGAIN", anything, "@gen"),
	rl("#:", "AG", "E", "IdZ"),
	rl(anything, "A", "^+:#", "&"),
	rl(" :", "A", "^+ ", "eI"),
	rl(anything, "A", "^%", "eI"),
	rl(nothing, "ARR", anything, "@r"),
	rl(anything, "ARR", anything, "&r"),
	rl(" :", "AR", nothing, "0r"),
	rl(anything, "AR", nothing, "3"),
	rl(anything, "AR", anything, "0r"),
	rl(anything, "AIR", anything, "er"),
	rl(anything, "AI", anything, "eI"),
	rl(anything, "AY", anything, "eI"),
	rl(anything, "AU", anything, "O"),
	rl("#:", "AL", nothing, "@l"),
	rl("#:", "ALS", nothing, "@lz"),
	rl(anything, "ALK", anything, "Ok"),
	rl(anything, "AL", "^", "Ol"),
	rl(" :", "ABLE", anything, "eIb@l"),
	rl(anything, "ABLE", anything, "@b@l"),
	rl(anything, "ANG", "+", "eIndZ"),
	rl("^", "A", "^#", "eI"),
	rl(anything, "A", anything, "&"),
	sentinelRule,
}

var bRules = []Rule{
	rl(nothing, "BE", "^#", "bI"),
	rl(anything, "BEING", anything, "biIN"),
	rl(nothing, "BOTH", nothing, "b@UT"),
	rl(nothing, "BUS", "#", "bIz"),
	rl(anything, "BUIL", anything, "bIl"),
	rl(anything, "B", anything, "b"),
	sentinelRule,
}

var cRules = []Rule{
	rl(nothing, "CH", "^", "k"),
	rl("^E", "CH", anything, "k"),
	rl(anything, "CH", anything, "tS"),
	rl(" S", "CI", "#", "saI"),
	rl(anything, "CI", "A", "S"),
	rl(anything, "CI", "O", "S"),
	rl(anything, "CI", "EN", "S"),
	rl(anything, "C", "+", "s"),
	rl(anything, "CK", anything, "k"),
	rl(anything, "COM", "%", "kVm"),
	rl(anything, "C", anything, "k"),
	sentinelRule,
}

var dRules = []Rule{
	rl("#:", "DED", nothing, "dId"),
	rl(".E", "D", nothing, "d"),
	rl("#:^E", "D", nothing, "t"),
	rl(nothing, "DE", "^#", "dI"),
	rl(nothing, "DO", nothing, "mDU"),
	rl(nothing, "DOES", anything, "dVz"),
	rl(nothing, "DOING", anything, "duIN"),
	rl(nothing, "DOW", anything, "daU"),
	rl(anything, "DU", "A", "dZu"),
	rl(anything, "D", anything, "d"),
	sentinelRule,
}

var eRules = []Rule{
	rl("#:", "E", nothing, ""),
	rl("':^", "E", nothing, ""),
	rl(" :", "E", nothing, "i"),
	rl("#", "ED", nothing, "d"),
	rl("#:", "E", "D ", ""),
	rl(anything, "EV", "ER", "ev"),
	rl(anything, "E", "^%", "i"),
	rl(anything, "ERI", "#", "iri"),
	rl(anything, "ERI", anything, "erI"),
	rl("#:", "ER", "#", "3"),
	rl(anything, "ER", "#", "er"),
	rl(anything, "ER", anything, "3"),
	rl(nothing, "EVEN", anything, "iven"),
	rl("#:", "E", "W", ""),
	rl("T", "EW", anything, "u"),
	rl("S", "EW", anything, "u"),
	rl("R", "EW", anything, "u"),
	rl("D", "EW", anything, "u"),
	rl("L", "EW", anything, "u"),
	rl("Z", "EW", anything, "u"),
	rl("N", "EW", anything, "u"),
	rl("J", "EW", anything, "u"),
	rl("TH", "EW", anything, "u"),
	rl("CH", "EW", anything, "u"),
	rl("SH", "EW", anything, "u"),
	rl(anything, "EW", anything, "ju"),
	rl(anything, "E", "O", "i"),
	rl("#:S", "ES", nothing, "Iz"),
	rl("#:C", "ES", nothing, "Iz"),
	rl("#:G", "ES", nothing, "Iz"),
	rl("#:Z", "ES", nothing, "Iz"),
	rl("#:X", "ES", nothing, "Iz"),
	rl("#:J", "ES", nothing, "Iz"),
	rl("#:CH", "ES", nothing, "Iz"),
	rl("#:SH", "ES", nothing, "Iz"),
	rl("#:", "E", "S ", ""),
	rl("#:", "ELY", nothing, "li"),
	rl("#:", "EMENT", anything, "ment"),
	rl(anything, "EFUL", anything, "fUl"),
	rl(anything, "EE", anything, "i"),
	rl(anything, "EARN", anything, "3n"),
	rl(nothing, "EAR", "^", "3"),
	rl(anything, "EAD", anything, "ed"),
	rl("#:", "EA", nothing, "i@"),
	rl(anything, "EA", "SU", "e"),
	rl(anything, "EA", anything, "i"),
	rl(anything, "EIGH", anything, "eI"),
	rl(anything, "EI", anything, "i"),
	rl(nothing, "EYE", anything, "aI"),
	rl(anything, "EY", anything, "i"),
	rl(anything, "EU", anything, "ju"),
	rl(anything, "E", anything, "e"),
	sentinelRule,
}

var fRules = []Rule{
	rl(anything, "FUL", anything, "fUl"),
	rl(anything, "F", anything, "f"),
	sentinelRule,
}

var gRules = []Rule{
	rl(anything, "GIV", anything, "gIv"),
	rl(nothing, "G", "I^", "g"),
	rl(anything, "GE", "T", "ge"),
	rl("SU", "GGES", anything, "gdZes"),
	rl(anything, "GG", anything, "g"),
	rl(" B#", "G", anything, "g"),
	rl(anything, "G", "+", "dZ"),
	rl(anything, "GREAT", anything, "greIt"),
	rl("#", "GH", anything, ""),
	rl(anything, "G", anything, "g"),
	sentinelRule,
}

var hRules = []Rule{
	rl(nothing, "HAV", anything, "h&v"),
	rl(nothing, "HERE", anything, "hir"),
	rl(nothing, "HOUR", anything, "aU3"),
	rl(anything, "HOW", anything, "haU"),
	rl(anything, "H", "#", "h"),
	rl(anything, "H", anything, ""),
	sentinelRule,
}

var iRules = []Rule{
	rl(nothing, "IAIN", nothing, "I@n"),
	rl(nothing, "ING", nothing, "IN"),
	rl(nothing, "IN", anything, "In"),
	rl(nothing, "I", nothing, "aI"),
	rl(anything, "IN", "D", "aIn"),
	rl(anything, "IER", anything, "i3"),
	rl("#:R", "IED", anything, "id"),
	rl(anything, "IED", nothing, "aId"),
	rl(anything, "IEN", anything, "ien"),
	rl(anything, "IE", "T", "aIe"),
	rl(" :", "I", "%", "aI"),
	rl(anything, "I", "%", "i"),
	rl(anything, "IE", anything, "i"),
	rl(anything, "I", "^+:#", "I"),
	rl(anything, "IR", "#", "aIr"),
	rl(anything, "IZ", "%", "aIz"),
	rl(anything, "IS", "%", "aIz"),
	rl(anything, "I", "D%", "aI"),
	rl("+^", "I", "^+", "I"),
	rl(anything, "I", "T%", "aI"),
	rl("#:^", "I", "^+", "I"),
	rl(anything, "I", "^+", "aI"),
	rl(anything, "IR", anything, "3"),
	rl(anything, "IGH", anything, "aI"),
	rl(anything, "ILD", anything, "aIld"),
	rl(anything, "IGN", nothing, "aIn"),
	rl(anything, "IGN", "^", "aIn"),
	rl(anything, "IGN", "%", "aIn"),
	rl(anything, "IQUE", anything, "ik"),
	rl("^", "I", "^#", "aI"),
	rl(anything, "I", anything, "I"),
	sentinelRule,
}

var jRules = []Rule{
	rl(anything, "J", anything, "dZ"),
	sentinelRule,
}

var kRules = []Rule{
	rl(nothing, "K", "N", ""),
	rl(anything, "K", anything, "k"),
	sentinelRule,
}

var lRules = []Rule{
	rl(anything, "LO", "C#", "l@U"),
	rl("L", "L", anything, ""),
	rl("#:^", "L", "%", "@l"),
	rl(anything, "LEAD", anything, "lid"),
	rl(anything, "L", anything, "l"),
	sentinelRule,
}

var mRules = []Rule{
	rl(anything, "MOV", anything, "muv"),
	rl("#", "MM", "#", "m"),
	rl(anything, "M", anything, "m"),
	sentinelRule,
}

var nRules = []Rule{
	rl("E", "NG", "+", "ndZ"),
	rl(anything, "NG", "R", "Ng"),
	rl(anything, "NG", "#", "Ng"),
	rl(anything, "NGL", "%", "Ng@l"),
	rl(anything, "NG", anything, "N"),
	rl(anything, "NK", anything, "Nk"),
	rl(nothing, "NOW", nothing, "naU"),
	rl("#", "NG", nothing, "Ng"),
	rl(anything, "N", anything, "n"),
	sentinelRule,
}

var oRules = []Rule{
	rl(anything, "OF", nothing, "@v"),
	rl(anything, "OROUGH", anything, "3@U"),
	rl("#:", "OR", nothing, "3"),
	rl("#:", "ORS", nothing, "3z"),
	rl(anything, "OR", anything, "Or"),
	rl(nothing, "ONE", anything, "wVn"),
	rl(anything, "OW", anything, "@U"),
	rl(nothing, "OVER", anything, "@Uv3"),
	rl(anything, "OV", anything, "Vv"),
	rl(anything, "O", "^%", "@U"),
	rl(anything, "O", "^EN", "@U"),
	rl(anything, "O", "^I#", "@U"),
	rl(anything, "OL", "D", "@Ul"),
	rl(anything, "OUGHT", anything, "Ot"),
	rl(anything, "OUGH", anything, "Vf"),
	rl(nothing, "OU", anything, "aU"),
	rl("H", "OU", "S#", "aU"),
	rl(anything, "OUS", anything, "@s"),
	rl(anything, "OUR", anything, "Or"),
	rl(anything, "OULD", anything, "Ud"),
	rl("^", "OU", "^L", "V"),
	rl(anything, "OUP", anything, "up"),
	rl(anything, "OU", anything, "aU"),
	rl(anything, "OY", anything, "oI"),
	rl(anything, "OING", anything, "@UIN"),
	rl(anything, "OI", anything, "oI"),
	rl(anything, "OOR", anything, "Or"),
	rl(anything, "OOK", anything, "Uk"),
	rl(anything, "OOD", anything, "Ud"),
	rl(anything, "OO", anything, "u"),
	rl(anything, "O", "E", "@U"),
	rl(anything, "O", nothing, "@U"),
	rl(anything, "OA", anything, "@U"),
	rl(nothing, "ONLY", anything, "@Unli"),
	rl(nothing, "ONCE", anything, "wVns"),
	rl(anything, "ON'T", anything, "@Unt"),
	rl("C", "O", "N", "0"),
	rl(anything, "O", "NG", "O"),
	rl(" :^", "O", "N", "V"),
	rl("I", "ON", anything, "@n"),
	rl("#:", "ON", nothing, "@n"),
	rl("#^", "ON", anything, "@n"),
	rl(anything, "O", "ST ", "@U"),
	rl(anything, "OF", "^", "Of"),
	rl(anything, "OTHER", anything, "VD3"),
	rl(anything, "OSS", nothing, "Os"),
	rl("#:^", "OM", anything, "Vm"),
	rl(anything, "O", anything, "0"),
	sentinelRule,
}

var pRules = []Rule{
	rl(anything, "PH", anything, "f"),
	rl(anything, "PEOP", anything, "pip"),
	rl(anything, "POW", anything, "paU"),
	rl(anything, "PUT", nothing, "pUt"),
	rl(anything, "P", anything, "p"),
	sentinelRule,
}

var qRules = []Rule{
	rl(anything, "QUAR", anything, "kwOr"),
	rl(anything, "QU", anything, "kw"),
	rl(anything, "Q", anything, "k"),
	sentinelRule,
}

var rRules = []Rule{
	rl(nothing, "RE", "^#", "ri"),
	rl(anything, "R", anything, "r"),
	sentinelRule,
}

var sRules = []Rule{
	rl(anything, "SH", anything, "S"),
	rl("#", "SION", anything, "Z@n"),
	rl(anything, "SOME", anything, "sVm"),
	rl("#", "SUR", "#", "Z3"),
	rl(anything, "SUR", "#", "S3"),
	rl("#", "SU", "#", "Zu"),
	rl("#", "SSU", "#", "Su"),
	rl("#", "SED", nothing, "zd"),
	rl("#", "S", "#", "z"),
	rl(anything, "SAID", anything, "sed"),
	rl("^", "SION", anything, "S@n"),
	rl(anything, "S", "S", ""),
	rl(".", "S", nothing, "z"),
	rl("#:.E", "S", nothing, "z"),
	rl("#:^##", "S", nothing, "z"),
	rl("#:^#", "S", nothing, "s"),
	rl("U", "S", nothing, "s"),
	rl(" :#", "S", nothing, "z"),
	rl(nothing, "SCH", anything, "sk"),
	rl(anything, "S", "C+", ""),
	rl("#", "SM", anything, "zm"),
	rl("#", "SN", "'", "z@n"),
	rl(anything, "S", anything, "s"),
	sentinelRule,
}

var tRules = []Rule{
	rl(nothing, "THE", nothing, "D@"),
	rl(anything, "TO", nothing, "tu"),
	rl(anything, "THAT", nothing, "D&t"),
	rl(nothing, "THIS", nothing, "DIs"),
	rl(nothing, "THEY", anything, "DeI"),
	rl(nothing, "THERE", anything, "Der"),
	rl(anything, "THER", anything, "D3"),
	rl(anything, "THEIR", anything, "Der"),
	rl(nothing, "THAN", nothing, "D&n"),
	rl(nothing, "THEM", nothing, "Dem"),
	rl(anything, "THESE", nothing, "Diz"),
	rl(nothing, "THEN", anything, "Den"),
	rl(anything, "THROUGH", anything, "Tru"),
	rl(anything, "THOSE", anything, "D@Uz"),
	rl(anything, "THOUGH", nothing, "D@U"),
	rl(nothing, "THUS", anything, "DVs"),
	rl(anything, "TH", anything, "T"),
	rl("#:", "TED", nothing, "tId"),
	rl("S", "TI", "#N", "tS"),
	rl(anything, "TI", "O", "S"),
	rl(anything, "TI", "A", "S"),
	rl(anything, "TIEN", anything, "S@n"),
	rl(anything, "TUR", "#", "tS3"),
	rl(anything, "TU", "A", "tSu"),
	rl(nothing, "TWO", anything, "tu"),
	rl(anything, "T", anything, "t"),
	sentinelRule,
}

var uRules = []Rule{
	rl(nothing, "UN", "I", "jun"),
	rl(nothing, "UN", anything, "Vn"),
	rl(nothing, "UPON", anything, "@pOn"),
	rl("T", "UR", "#", "Ur"),
	rl("S", "UR", "#", "Ur"),
	rl("R", "UR", "#", "Ur"),
	rl("D", "UR", "#", "Ur"),
	rl("L", "UR", "#", "Ur"),
	rl("Z", "UR", "#", "Ur"),
	rl("N", "UR", "#", "Ur"),
	rl("J", "UR", "#", "Ur"),
	rl("TH", "UR", "#", "Ur"),
	rl("CH", "UR", "#", "Ur"),
	rl("SH", "UR", "#", "Ur"),
	rl(anything, "UR", "#", "jUr"),
	rl(anything, "UR", anything, "3"),
	rl(anything, "U", "^ ", "V"),
	rl(anything, "U", "^^", "V"),
	rl(anything, "UY", anything, "aI"),
	rl(" G", "U", "#", ""),
	rl("G", "U", "%", ""),
	rl("G", "U", "#", "w"),
	rl("#N", "U", anything, "ju"),
	rl("T", "U", anything, "u"),
	rl("S", "U", anything, "u"),
	rl("R", "U", anything, "u"),
	rl("D", "U", anything, "u"),
	rl("L", "U", anything, "u"),
	rl("Z", "U", anything, "u"),
	rl("N", "U", anything, "u"),
	rl("J", "U", anything, "u"),
	rl("TH", "U", anything, "u"),
	rl("CH", "U", anything, "u"),
	rl("SH", "U", anything, "u"),
	rl(anything, "U", anything, "ju"),
	sentinelRule,
}

var vRules = []Rule{
	rl(anything, "VIEW", anything, "vju"),
	rl(anything, "V", anything, "v"),
	sentinelRule,
}

var wRules = []Rule{
	rl(nothing, "WERE", anything, "w3"),
	rl(anything, "WA", "S", "w0"),
	rl(anything, "WA", "T", "w0"),
	rl(anything, "WHERE", anything, "hwer"),
	rl(anything, "WHAT", anything, "hw0t"),
	rl(anything, "WHOL", anything, "h@Ul"),
	rl(anything, "WHO", anything, "hu"),
	rl(anything, "WH", anything, "hw"),
	rl(anything, "WAR", anything, "wOr"),
	rl(anything, "WOR", "^", "w3"),
	rl(anything, "WR", anything, "r"),
	rl(anything, "W", anything, "w"),
	sentinelRule,
}

var xRules = []Rule{
	rl(anything, "X", anything, "ks"),
	sentinelRule,
}

var yRules = []Rule{
	rl(anything, "YOUNG", anything, "jVN"),
	rl(nothing, "YOU", anything, "ju"),
	rl(nothing, "YES", anything, "jes"),
	rl(nothing, "Y", anything, "j"),
	rl("#:^", "Y", nothing, "i"),
	rl("#:^", "Y", "I", "i"),
	rl(" :", "Y", nothing, "aI"),
	rl(" :", "Y", "#", "aI"),
	rl(" :", "Y", "^+:#", "I"),
	rl(" :", "Y", "^#", "aI"),
	rl(anything, "Y", anything, "I"),
	sentinelRule,
}

var zRules = []Rule{
	rl(anything, "Z", anything, "z"),
	sentinelRule,
}

// rules mirrors static Rule *Rules[]: index 0 is punctuation, 1..26 A..Z.
var rules = [][]Rule{
	punctRules,
	aRules, bRules, cRules, dRules, eRules, fRules, gRules,
	hRules, iRules, jRules, kRules, lRules, mRules, nRules,
	oRules, pRules, qRules, rRules, sRules, tRules, uRules,
	vRules, wRules, xRules, yRules, zRules,
}

var cardinals = []string{
	"zero", "one", "two", "three", "four",
	"five", "six", "seven", "eight", "nine",
	"ten", "eleven", "twelve", "thirteen", "fourteen",
	"fifteen", "sixteen", "seventeen", "eighteen", "nineteen",
}

var twenties = []string{
	"twenty", "thirty", "forty", "fifty",
	"sixty", "seventy", "eighty", "ninety",
}

/*
** Translate a number to phonemes.  This version is for CARDINAL numbers.
**       Note: this is recursive.
 */
func xlateCardinal(value int, phone *Darray) int {
	nph := 0

	if value < 0 {
		nph += xlateString("minus", phone)
		value = -value

		if value < 0 /* Overflow!  -32768 */ {
			nph += xlateString("a lot", phone)
			return nph
		}
	}

	if value >= 1000000000 /* Billions */ {
		nph += xlateCardinal(value/1000000000, phone)
		nph += xlateString("billion", phone)
		value = value % 1000000000

		if value == 0 {
			return nph /* Even billion */
		}

		if value < 100 {
			nph += xlateString("and", phone)
		}

		/* as in THREE BILLION AND FIVE */
	}

	if value >= 1000000 /* Millions */ {
		nph += xlateCardinal(value/1000000, phone)
		nph += xlateString("million", phone)
		value = value % 1000000

		if value == 0 {
			return nph /* Even million */
		}

		if value < 100 {
			nph += xlateString("and", phone)
		}

		/* as in THREE MILLION AND FIVE */
	}

	/* Thousands 1000..1099 2000..99999 */
	/* 1100 to 1999 is eleven-hunderd to ninteen-hunderd */

	if (value >= 1000 && value <= 1099) || value >= 2000 {
		nph += xlateCardinal(value/1000, phone)
		nph += xlateString("thousand", phone)
		value = value % 1000

		if value == 0 {
			return nph /* Even thousand */
		}

		if value < 100 {
			nph += xlateString("and", phone)
		}

		/* as in THREE THOUSAND AND FIVE */
	}

	if value >= 100 {
		nph += xlateString(cardinals[value/100], phone)
		nph += xlateString("hundred", phone)
		value = value % 100

		if value == 0 {
			return nph /* Even hundred */
		}
	}

	if value >= 20 {
		nph += xlateString(twenties[(value-20)/10], phone)
		value = value % 10

		if value == 0 {
			return nph /* Even ten */
		}
	}

	nph += xlateString(cardinals[value], phone)

	return nph
}

func isvowel(chr byte) bool {
	return chr == 'A' || chr == 'E' || chr == 'I' ||
		chr == 'O' || chr == 'U'
}

func isconsonant(chr byte) bool {
	return isupper(chr) && !isvowel(chr)
}

// charAt reads word[i] with the C pointer arithmetic made safe: positions
// before the start of the (space-prefixed) word buffer and past its NUL
// read as 0, which fails every matcher naturally. In the C++ these reads
// are unreachable (the prepended space guards the backward walk and the
// appended space/NUL guard the forward one).
func charAt(word []byte, i int) byte {
	if i < 0 || i >= len(word) {
		return 0
	}
	return word[i]
}

func leftmatch(pattern string, word []byte, text int) bool {
	if len(pattern) == 0 {
		/* null string matches any context */
		return true
	}

	/* point to last character in pattern string */
	count := len(pattern)
	pat := count - 1

	for ; count > 0; pat, count = pat-1, count-1 {
		p := pattern[pat]

		/* First check for simple text or space */
		if isalpha(p) || p == '\'' || p == ' ' {
			if p != charAt(word, text) {
				return false
			}
			text--
			continue
		}

		switch p {
		case '#': /* One or more vowels */
			if !isvowel(charAt(word, text)) {
				return false
			}

			text--

			for isvowel(charAt(word, text)) {
				text--
			}

		case ':': /* Zero or more consonants */
			for isconsonant(charAt(word, text)) {
				text--
			}

		case '^': /* One consonant */
			if !isconsonant(charAt(word, text)) {
				return false
			}

			text--

		case '.': /* B, D, V, G, J, L, M, N, R, W, Z */
			c := charAt(word, text)
			if c != 'B' && c != 'D' && c != 'V' &&
				c != 'G' && c != 'J' && c != 'L' &&
				c != 'M' && c != 'N' && c != 'R' &&
				c != 'W' && c != 'Z' {
				return false
			}

			text--

		case '+': /* E, I or Y (front vowel) */
			c := charAt(word, text)
			if c != 'E' && c != 'I' && c != 'Y' {
				return false
			}

			text--

		default: /* '%' and any other bad pattern char */
			// fprintf(stderr, "Bad char in left rule: '%c'\n", *pat);
			return false
		}
	}

	return true
}

func rightmatch(pattern string, word []byte, text int) bool {
	if len(pattern) == 0 {
		/* null string matches any context */
		return true
	}

	for pat := 0; pat < len(pattern); pat++ {
		p := pattern[pat]

		/* First check for simple text or space */
		if isalpha(p) || p == '\'' || p == ' ' {
			if p != charAt(word, text) {
				return false
			}
			text++
			continue
		}

		switch p {
		case '#': /* One or more vowels */
			if !isvowel(charAt(word, text)) {
				return false
			}

			text++

			for isvowel(charAt(word, text)) {
				text++
			}

		case ':': /* Zero or more consonants */
			for isconsonant(charAt(word, text)) {
				text++
			}

		case '^': /* One consonant */
			if !isconsonant(charAt(word, text)) {
				return false
			}

			text++

		case '.': /* B, D, V, G, J, L, M, N, R, W, Z */
			c := charAt(word, text)
			if c != 'B' && c != 'D' && c != 'V' &&
				c != 'G' && c != 'J' && c != 'L' &&
				c != 'M' && c != 'N' && c != 'R' &&
				c != 'W' && c != 'Z' {
				return false
			}

			text++

		case '+': /* E, I or Y (front vowel) */
			c := charAt(word, text)
			if c != 'E' && c != 'I' && c != 'Y' {
				return false
			}

			text++

		case '%': /* ER, E, ES, ED, ING, ELY (a suffix) */
			if charAt(word, text) == 'E' {
				text++

				if charAt(word, text) == 'L' {
					text++

					if charAt(word, text) == 'Y' {
						text++
						break
					}
					// Don't gobble L
					break
				} else if c := charAt(word, text); c == 'R' || c == 'S' || c == 'D' {
					text++
				}

				break
			} else if charAt(word, text) == 'I' {
				text++

				if charAt(word, text) == 'N' {
					text++

					if charAt(word, text) == 'G' {
						text++
						break
					}
				}

				return false
			} else {
				return false
			}

		default:
			// fprintf(stderr, "Bad char in right rule:'%c'\n", *pat);
			return false
		}
	}

	return true
}

func phoneCat(arg *Darray, s string) {
	for i := 0; i < len(s); i++ {
		arg.Put(int(s[i]))
	}
}

func findRule(arg *Darray, word []byte, index int, ruleList []Rule) int {
	for i := 0; ; /* Search for the rule */ i++ {
		rule := &ruleList[i]
		match := rule.match

		if rule.end {
			/* bad symbol! */
			// fprintf(stderr, "Error: Can't find rule for: '%c' in \"%s\"\n", ...);
			return index + 1 /* Skip it! */
		}

		remainder := index
		mi := 0
		for mi < len(match) {
			if match[mi] != charAt(word, remainder) {
				break
			}
			mi++
			remainder++
		}

		if mi < len(match) {
			continue /* found missmatch */
		}

		if !leftmatch(rule.left, word, index-1) {
			continue
		}

		if !rightmatch(rule.right, word, remainder) {
			continue
		}

		phoneCat(arg, rule.out)

		return remainder
	}
}

func guessWord(arg *Darray, word []byte) {
	index := 1 /* Skip the initial blank */

	for {
		var t int /* First letter of match part */
		if isupper(word[index]) {
			t = int(word[index]-'A') + 1
		} else {
			t = 0
		}

		index = findRule(arg, word, index, rules[t])

		if word[index] == 0 {
			break
		}
	}
}

// nrl mirrors static int NRL(const char *s, int n, darray *phone).
func nrl(s []byte, n int, phone *Darray) int {
	old := phone.GetSize()
	word := make([]byte, 0, n+3)
	word = append(word, ' ')

	for i := 0; i < n; i++ {
		ch := s[i]

		if islower(ch) {
			ch = toupper(ch)
		}

		word = append(word, ch)
	}

	word = append(word, ' ') // kinda unnecessary
	word = append(word, 0)
	guessWord(phone, word)
	return phone.GetSize() - old
}

func spellOut(word []byte, n int, phone *Darray) int {
	nph := 0

	for i := 0; i < n; i++ {
		nph += xlateString(asciiNames[word[i]&0x7F], phone)
	}

	return nph
}

func suspectWord(s []byte, n int) bool {
	seenLower := false
	seenUpper := false
	seenVowel := false
	last := byte(0)

	for i := 0; i < n; i++ {
		ch := s[i]

		if i != 0 && last != '-' && isupper(ch) {
			seenUpper = true
		}

		if islower(ch) {
			seenLower = true
			ch = toupper(ch)
		}

		if ch == 'A' || ch == 'E' || ch == 'I' || ch == 'O' || ch == 'U' || ch == 'Y' {
			seenVowel = true
		}

		last = ch
	}

	if !seenVowel || (seenUpper && seenLower) || !seenLower {
		return true
	}
	return false
}

func xlateWord(word []byte, n int, phone *Darray) int {
	nph := 0
	w := 0

	if word[w] != '[' {
		if suspectWord(word[w:], n) {
			return spellOut(word[w:], n, phone)
		}
		nph += nrl(word[w:], n, phone)
	} else {
		w++
		n--
		if n-1 >= 0 && word[w+n-1] == ']' {
			n--
		}

		for n > 0 {
			n--
			phone.Put(int(word[w]))
			w++
			nph++
		}
	}

	phone.Put(' ')

	return nph + 1
}

// XlateString mirrors int xlate_string(const char *string, darray *phone).
func xlateString(aString string, phone *Darray) int {
	return xlateStringBytes([]byte(aString), phone)
}

func xlateStringBytes(input []byte, phone *Darray) int {
	// NUL-terminate so the s[1] lookahead reads mirror the C string reads.
	s := make([]byte, 0, len(input)+1)
	s = append(s, input...)
	s = append(s, 0)

	nph := 0
	i := 0

	for isspace(s[i]) {
		i++
	}

	for s[i] != 0 {
		ch := s[i]
		word := i

		if isalpha(ch) {
			for {
				ch = s[i]
				if isalpha(ch) || ((ch == '\'' || ch == '-' || ch == '.') && isalpha(s[i+1])) {
					i++
					continue
				}
				break
			}

			ch = s[i]
			if ch == 0 || isspace(ch) || ispunct(ch) || (isdigit(ch) && !suspectWord(s[word:], i-word)) {
				nph += xlateWord(s[word:], i-word, phone)
			} else {
				for s[i] != 0 && !isspace(s[i]) && !ispunct(s[i]) {
					i++
				}

				nph += spellOut(s[word:], i-word, phone)
			}
		} else {
			if isdigit(ch) || (ch == '-' && isdigit(s[i+1])) {
				sign := 1
				if ch == '-' {
					sign = -1
				}
				value := 0

				if sign < 0 {
					i++
					ch = s[i]
				}

				for isdigit(s[i]) {
					ch = s[i]
					value = value*10 + int(ch) - '0'
					i++
				}
				ch = s[i]

				if ch == '.' && isdigit(s[i+1]) {
					i++
					word = i
					nph += xlateCardinal(value*sign, phone)
					nph += xlateString("point", phone)

					for isdigit(s[i]) {
						i++
					}

					nph += spellOut(s[word:], i-word, phone)
				} else {
					/* check for ordinals, date, time etc. can go in here */
					nph += xlateCardinal(value*sign, phone)
				}
			} else {
				if ch == '[' && strings.IndexByte(string(s[i:]), ']') >= 0 {
					thisword := i

					for s[i] != 0 && s[i] != ']' {
						i++
					}
					if s[i] == ']' {
						i++
					}

					nph += xlateWord(s[thisword:], i-thisword, phone)
				} else {
					if ispunct(ch) {
						switch ch {
						case '!', '?', '.':
							i++
							phone.Put('.')
							break

						case '"', ':', '-', ';', ',', '(', ')':
							i++
							phone.Put(' ')
							break

						case '[':
							e := strings.IndexByte(string(s[i:]), ']')
							if e >= 0 {
								end := i + e // absolute index of the ']'
								i++          // skip '['
								for i < end {
									phone.Put(int(s[i]))
									i++
								}
								i++ // s = e + 1 (skip the ']')
								break
							}
							// fallthrough
							fallthrough
						default:
							nph += spellOut(s[word:], 1, phone)
							i++
							break
						}
					} else {
						for s[i] != 0 && !isspace(s[i]) {
							i++
						}

						nph += spellOut(s[word:], i-word, phone)
					}
				}

				for isspace(s[i]) {
					i++
				}
			}
		}
	}

	return nph
}

// XlateString mirrors the tts.h extern: int xlate_string(const char
// *string, darray *phone).
func XlateString(aString string, phone *Darray) int {
	return xlateString(aString, phone)
}

/* ctype.h equivalents for the ASCII byte domain (the C++ calls these with
   char values; bytes >= 0x80 are simply not any of these classes). */

func isalpha(c byte) bool {
	return isupper(c) || islower(c)
}

func isupper(c byte) bool {
	return c >= 'A' && c <= 'Z'
}

func islower(c byte) bool {
	return c >= 'a' && c <= 'z'
}

func isdigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isspace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

func ispunct(c byte) bool {
	// printable, not alnum, not space (ASCII 33..126 minus alnum).
	if c < '!' || c > '~' {
		return false
	}
	return !isalnum(c)
}

func isalnum(c byte) bool {
	return isalpha(c) || isdigit(c)
}

func toupper(c byte) byte {
	if islower(c) {
		return c - 'a' + 'A'
	}
	return c
}
