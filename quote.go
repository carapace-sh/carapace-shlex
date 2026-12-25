package shlex

import (
	"regexp"
	"strings"
	"unicode"
)

// posixQuoteWord quotes a word for tcsh, the only remaining consumer.
// Uses double-quote wrapping with escape sequences for $, `, " and \.
// Newlines are emitted as backslash-newline, which tcsh preserves inside
// double quotes (unlike bash, which drops it). Tab and CR are emitted
// literally inside double quotes
// since they are safe there and not backslash-escaped by the shell.
// Safe words (no special chars) are returned as-is.
func posixQuoteWord(s string) string {
	if s == "" {
		return `""`
	}
	if isInertBareword(s, Tcsh, tcshExtraRunes) {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	b.WriteString(posixStringEscape(s))
	b.WriteByte('"')
	return b.String()
}

// zshQuoteWord quotes a word for zsh using bash string escaping, judging
// inertness on zsh's own operator set (e.g. ;|, >>|) rather than bash's.
func zshQuoteWord(s string) string {
	return quoteWrapped(s, Zsh, bashStringEscape)
}

// posixStringEscape escapes the content of a tcsh double-quoted string
// (the characters $, ` and ") without supplying the quotes. Newlines are
// emitted as backslash-newline, which tcsh preserves inside double
// quotes. bash, zsh and oil instead treat it as a line
// continuation and drop the newline; use bashStringEscape for those.
func posixStringEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '$':
			b.WriteString(`\$`)
		case '`':
			b.WriteString("\\`")
		case '\n':
			b.WriteString(`\` + "\n")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bashStringEscape escapes the content of a bash/zsh/oil double-quoted
// string (the characters $, `, ", and \) without supplying the quotes.
// Newlines are emitted as a quote-close/reopen sequence "'\n'" because
// bash treats backslash-newline inside double quotes as a line
// continuation and drops it; this requires the caller to wrap the result
// in double quotes.
func bashStringEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '$':
			b.WriteString(`\$`)
		case '`':
			b.WriteString("\\`")
		case '\n':
			b.WriteString(`"'`)
			b.WriteRune('\n')
			b.WriteString(`'"`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// bashQuoteWord quotes a word for bash/oil using bashStringEscape.
func bashQuoteWord(s string) string {
	return quoteWrapped(s, Bash, bashStringEscape)
}

// quoteWrapped wraps the output of the given escaper in double quotes,
// leaving inert barewords as-is. A word is inert when it stands as a
// single argument in unquoted position: it lexes back to exactly one
// token (operators like a bare | included) or to word fragments glued
// by non-structural wordbreaks (the Tokens.Words() argument view), and
// contains none of the extraRunes that act above the lexer (expansion,
// glob, comment, history, brace, tilde), so words like /tmp, -n, 2+2
// or --bool=false stay bare.
func quoteWrapped(s string, format Format, escape func(string) string) string {
	if s == "" {
		return `""`
	}
	if isInertBareword(s, format, posixExtraRunes) {
		return s
	}
	return `"` + escape(s) + `"`
}

// isInertBareword reports whether the word stands as a single inert
// argument in unquoted position for the format: lexing it bare must
// yield exactly one token (word or operator), or word fragments glued
// by non-structural wordbreaks, and it must contain none of the
// extraRunes that act above the lexer.
func isInertBareword(s string, format Format, extraRunes string) bool {
	if s == "" || strings.ContainsAny(s, extraRunes) {
		return false
	}
	tokens, err := Split(s, format)
	if err != nil {
		return false
	}
	// a zero-span empty word token is an artifact of a trailing
	// operator, not a separate word
	var nonEmpty []Token
	for i := range tokens {
		tk := &tokens[i]
		if tk.Span.Start == tk.Span.End && tk.Value == "" {
			continue
		}
		nonEmpty = append(nonEmpty, *tk)
	}
	switch {
	case len(nonEmpty) == 0:
		return false
	case len(nonEmpty) == 1:
		switch nonEmpty[0].Type {
		case WORD_TOKEN, WORDBREAK_TOKEN:
			return true
		default:
			return false
		}
	}
	// COMP_WORDBREAKS characters like =, : and @ break completion words
	// but not arguments: fragments glued by non-structural wordbreaks
	// form one argument and stay bare. Any structural operator (pipeline,
	// list, redirect, substitution scope) forces quoting, and so does a
	// leading or trailing wordbreak (zsh expands a leading = into the
	// path of a command, a trailing one leaves the word incomplete).
	for i := range nonEmpty {
		if i > 0 && !nonEmpty[i-1].adjoins(nonEmpty[i]) {
			return false
		}
		switch {
		case nonEmpty[i].Type == WORD_TOKEN:
		case nonEmpty[i].Type == WORDBREAK_TOKEN:
			if isStructuralWordbreak(nonEmpty[i].WordbreakType) || i == 0 || i == len(nonEmpty)-1 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// isStructuralWordbreak reports whether the wordbreak type changes the
// parse of the surrounding command: pipelines, lists, redirections,
// substitution scopes. The remaining types (WORDBREAK_UNKNOWN,
// WORDBREAK_CUSTOM) are COMP_WORDBREAKS-style characters that break
// completion words but not arguments.
func isStructuralWordbreak(w WordbreakType) bool {
	return w.IsPipelineDelimiter() || w.IsRedirect() ||
		w == WORDBREAK_SUBSTITUTION_OPEN || w == WORDBREAK_SUBSTITUTION_CLOSE ||
		w == WORDBREAK_BRACKET || w == WORDBREAK_OUTPUT_CAPTURE ||
		w == WORDBREAK_LAMBDA_PIPE
}

// posixExtraRunes are the bash/zsh/oil runes acting above the lexer:
// expansion ($, `), glob (*, ?, [, ]), history (!), brace expansion ({)
// and tilde, plus the quoting, escape and whitespace runes. Grammar
// operators (|, ;, &, <, >, parens) are covered by the lexer check, so
// a word that is itself a single operator stays bare.
const posixExtraRunes = "\"' \t\n\r\\`$*?[]!{~"

// fishExtraRunes are the fish runes acting above the lexer: expansion
// ($), glob (*, ?), deprecated stderr redirect (^), brace expansion ({)
// and tilde, plus the quoting, escape and whitespace runes.
const fishExtraRunes = "\"' \t\n\r\\$*?^~{"

// tcshExtraRunes are the tcsh runes acting above the lexer: expansion
// ($, `), glob (*, ?, [, ]), history (!), brace expansion ({) and tilde,
// plus the quoting, escape and whitespace runes.
const tcshExtraRunes = "\"' \t\n\r\\`$*?[]!{~"

// fishQuoteWord quotes a word for fish.
// Fish double quotes escape only ", $, \, and newline.
// Backtick is a regular character in fish (not command substitution).
func fishQuoteWord(s string) string {
	if s == "" {
		return `""`
	}
	if isInertBareword(s, Fish, fishExtraRunes) {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	b.WriteString(fishStringEscape(s))
	b.WriteByte('"')
	return b.String()
}

// fishStringEscape escapes the content of a fish double-quoted string
// (the characters ", $, and \) without supplying the quotes.
// Backtick is a regular character in fish (not command substitution).
// A raw newline is emitted verbatim: fish treats backslash-newline inside
// double quotes as a line continuation and drops it.
func fishStringEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '$':
			b.WriteString(`\$`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// hilbishQuoteWord quotes a word for hilbish.
// Matches hilbish's own completion insertion style (complete.go
// escapeFilename via charEscapeMap): metacharacters are backslash-escaped
// in barewords rather than the word being quoted. Backslash and semicolon
// are escaped too even though hilbish's charEscapeMap omits them — without
// them a joined line would not round-trip (a raw \ is dropped by the sh
// parser, a raw ; splits the command). Tab is escaped for the same
// reason; newline and carriage return cannot be escaped this way (a
// backslash before them is a line continuation that drops them), so
// words containing them are wrapped in double quotes instead, where the
// lexer preserves them.
func hilbishQuoteWord(s string) string {
	if s == "" {
		return `""`
	}
	if (hilbishFormat{}).IsBareWord(s) {
		return s
	}
	// a raw newline is preserved inside double quotes, while outside
	// them (and backslash-newline) it is a line continuation that drops
	// the newline from the word
	if strings.ContainsAny(s, "\n\r") {
		var b strings.Builder
		b.WriteByte('"')
		for _, r := range s {
			switch r {
			case '"', '`', '$', '\\':
				b.WriteByte('\\')
				b.WriteRune(r)
			default:
				b.WriteRune(r)
			}
		}
		b.WriteByte('"')
		return b.String()
	}
	if !strings.ContainsAny(s, "\"'` ()[]{}$&*?#~><|\\;\t") {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '"', '\'', '`', ' ', '(', ')', '[', ']', '{', '}', '$', '&', '*', '?', '#', '~', '>', '<', '|', '\\', ';':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\t':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// elvishQuoteWord quotes a word for elvish.
// Elvish barewords allow: letters, digits, -_:~./\@%+! and non-ASCII printable.
// Single quotes: two consecutive single-quote chars produce one literal quote.
// Empty string uses single-quoted empty (matching elvish Quote).
func elvishQuoteWord(s string) string {
	if s == "" {
		return `''`
	}
	if isElvishBareword(s) {
		return s
	}
	var b strings.Builder
	b.WriteByte('\'')
	b.WriteString(elvishStringEscape(s))
	b.WriteByte('\'')
	return b.String()
}

// elvishStringEscape escapes the content of an elvish single-quoted string
// (two consecutive single-quote characters produce one literal quote)
// without supplying the quotes.
func elvishStringEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\'' {
			b.WriteString("''")
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isElvishBareword reports whether s is a valid elvish bareword (strict context).
// Matches elvish's allowedInBareword with strictExpr context: = and , are
// not allowed, and <>*^ are not allowed (those are CmdExpr-only).
func isElvishBareword(s string) bool {
	if s[0] == '~' {
		return false
	}
	for _, r := range s {
		if !isElvishBarewordRune(r) {
			return false
		}
	}
	return true
}

// isElvishBarewordRune reports whether r is allowed in an elvish bareword
// in strict expression context.
func isElvishBarewordRune(r rune) bool {
	return isElvishVariableNameRune(r) ||
		r == '.' || r == '/' || r == '\\' || r == '@' ||
		r == '%' || r == '+' || r == '!'
}

// isElvishVariableNameRune reports whether r is allowed in an elvish
// variable name (also the base for bareword characters).
func isElvishVariableNameRune(r rune) bool {
	return r >= 0x80 && unicode.IsPrint(r) ||
		'0' <= r && r <= '9' ||
		'a' <= r && r <= 'z' ||
		'A' <= r && r <= 'Z' ||
		r == '-' || r == '_' || r == ':' || r == '~'
}

// nushellQuoteWord quotes a word for nushell.
// Uses double-quote wrapping with C-style escapes for \ and ".
func nushellQuoteWord(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " {}()[]<>$&\"'|;#`*?~\n\r\t\\") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// nushellStringEscape escapes the content of a nushell double-quoted
// string (the characters \ and "), with control characters written
// using nushell's own escape sequences, without supplying the quotes.
// Unlike tcsh, nushell treats $ and ` as literal inside double quotes,
// so they are left as-is; because unrecognized escapes are parse errors
// in nushell, only sequences from the nushell escape set are emitted.
func nushellStringEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// powershellQuoteWord quotes a word for PowerShell.
// Uses double-quote wrapping with backtick escaping so complex arguments
// (e.g. split values) are uniformly escapable: single-quoted strings only
// offer quote doubling, which does not cover the expansion classes.
func powershellQuoteWord(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " '\"`$&|;<>(){}@,#\n\r\t‘’‚‛“”„") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '“', '”', '„':
			b.WriteByte('`')
			b.WriteRune(r)
		case '`':
			b.WriteString("``")
		case '$':
			b.WriteString("`$")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// powershellStringEscape escapes the content of a PowerShell single-quoted
// string (a doubled quote produces one literal quote) without supplying
// the quotes. PowerShell terminates a single-quoted string on the ASCII
// apostrophe and on the typographic single-quote class (‘ ’ ‚ ‛) alike,
// so all of them are doubled; the typographic double-quote class is inert
// inside single quotes.
func powershellStringEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\'', '‘', '’', '‚', '‛':
			b.WriteRune(r)
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// xonshExtraRunes are the xonsh runes acting above the lexer: Python
// sigils ($, @), glob (*, ?), and tilde, plus the quoting, escape and
// whitespace runes. Grammar operators (|, ;, &, <, >, parens, brackets)
// are covered by the lexer check, so a word that is itself a single
// operator stays bare.
const xonshExtraRunes = "\"' \t\n\r\\$@*?{~"

// xonshQuoteWord quotes a word for xonsh.
// Uses Python single-quote wrapping with \ escapes.
func xonshQuoteWord(s string) string {
	if s == "" {
		return `""`
	}
	// lexing inertness (wordbreak-glued words like a=b are single
	// arguments), minus digit-leading numeric expressions which Python
	// evaluates silently in xonsh (2+2 computes 4)
	if isInertBareword(s, Xonsh, xonshExtraRunes) && !xonshEvaluates(s) {
		return s
	}
	var b strings.Builder
	b.WriteByte('\'')
	b.WriteString(xonshStringEscape(s))
	b.WriteByte('\'')
	return b.String()
}

// xonshEvaluates reports whether the word is a digit-leading numeric
// expression Python evaluates silently in xonsh (e.g. 0x1f -> 31,
// 1_000, 2. -> 2.0, 2e3 -> 2000.0, plain 42 -> 42, 2+2 -> 4). Words
// that fail to parse stay inert in subprocess mode.
func xonshEvaluates(s string) bool {
	if s == "" || s[0] < '0' || s[0] > '9' {
		return false
	}
	return strings.ContainsAny(s, "+-*/%") || xonshNumericWordRe.MatchString(s)
}

// xonshStringEscape escapes the content of a xonsh (Python)
// single-quoted string with backslash escapes for quote, backslash and
// newline (a raw newline is a syntax error in a Python string literal,
// and a raw carriage return is normalized to a newline by the tokenizer
// while reading the source) without supplying the quotes. Note that the
// shlex lexer does not unescape \n (Value differs from the actual xonsh
// value).
func xonshStringEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\'':
			b.WriteString(`\'`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// cmdQuoteWord quotes a word for cmd.exe.
// Uses double-quote wrapping for spaces. Since cmd.exe has no escape
// mechanism inside double quotes (^ is literal inside quotes), a literal
// " is handled by closing the quote, escaping the " with ^, and reopening:
// "hello"^"world" — this produces the literal text hello"world.
func cmdQuoteWord(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \"&|<>()^,;=%!\t\n\r") {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		if r == '"' {
			b.WriteString(`"^"`)
		} else {
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// quoteInserter is an optional interface for formats whose insertion
// quoting differs from the POSIX-style default (PowerShell escapes with
// the backtick, cmd doubles the quote and treats ^ literally inside
// double quotes).
type quoteInserter interface {
	QuoteInsertion(state LexerState, value string) string
}

// QuoteInsertion implements quoteInserter for PowerShell. Inside double
// quotes the escape character is the backtick, not the backslash, and the
// typographic double-quote class ( “ ” „ ) terminates the string just
// like the ASCII quote; other states use the default rules, except that
// inside single quotes the typographic single-quote class is doubled like
// the ASCII apostrophe.
func (powershellFormat) QuoteInsertion(state LexerState, value string) string {
	switch state {
	case QUOTING_ESCAPING_STATE:
		var b strings.Builder
		b.WriteByte('"')
		for _, r := range value {
			switch r {
			case '"', '“', '”', '„':
				b.WriteByte('`')
				b.WriteRune(r)
			case '`':
				b.WriteString("``")
			case '$':
				b.WriteString("`$")
			default:
				b.WriteRune(r)
			}
		}
		b.WriteByte('"')
		return b.String()
	case QUOTING_STATE:
		return `'` + powershellStringEscape(value) + `'`
	}
	return quoteInsertionDefault(powershellFormat{}, state, value)
}

// QuoteInsertion implements quoteInserter for cmd. The escape character
// is literal inside double quotes, so the quote itself is doubled; other
// states use the default rules.
func (cmdFormat) QuoteInsertion(state LexerState, value string) string {
	if state == QUOTING_ESCAPING_STATE {
		return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
	}
	return quoteInsertionDefault(cmdFormat{}, state, value)
}

func quoteInsertion(f formatImpl, state LexerState, value string) string {
	if qi, ok := f.(quoteInserter); ok {
		return qi.QuoteInsertion(state, value)
	}
	return quoteInsertionDefault(f, state, value)
}

// quoteInsertionDefault quotes value for insertion at a cursor in the
// given lexer state using the format's quoting primitives: quoting
// states are closed with the format's own escape rules, and barewords
// are quoted as a complete word (the QuoteWord rules).
func quoteInsertionDefault(f formatImpl, state LexerState, value string) string {
	if _, ok := f.(stopParsingToken); ok && state == STOP_PARSING_STATE {
		return value // raw mode: nothing is quoted
	}

	switch state {
	case QUOTING_STATE: // inside single quotes: close them
		switch {
		case f.NonEscapingQuoteBackslashEscapes():
			// the backslash must be escaped first, or a value
			// containing both \ and ' does not round-trip
			return `'` + strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `'`, `\'`) + `'`
		case f.NonEscapingQuoteEscapes():
			return `'` + strings.ReplaceAll(value, `'`, `''`) + `'`
		default:
			return `'` + strings.ReplaceAll(value, `'`, `'"'"'`) + `'`
		}

	case QUOTING_ESCAPING_STATE: // inside double quotes: close them
		if f.EscapeNotInEscapingQuote() {
			// the escape character is literal inside double quotes
			// (cmd): the quote itself is doubled instead
			return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
		}
		return `"` + escapeDoubleQuote(f, value) + `"`

	case QUOTING_TRIPLE_STATE: // inside '''...''': close them
		if escaper, ok := f.(tripleQuoteEscaper); ok && escaper.TripleQuoteEscapes() {
			// the backslash must be escaped first, or a value
			// containing both \ and ' does not round-trip
			escaped := strings.ReplaceAll(value, `\`, `\\`)
			return `'''` + strings.ReplaceAll(escaped, `'`, `\'`) + `'''`
		}
		return `'''` + strings.ReplaceAll(value, `'`, `\'`) + `'''`

	case QUOTING_TRIPLE_ESCAPING_STATE: // inside """...""": close them
		escaped := strings.ReplaceAll(value, `\`, `\\`)
		return `"""` + strings.ReplaceAll(escaped, `"`, `\"`) + `"""`

	default: // bareword: quote as a complete word
		return f.QuoteWord(value)
	}
}

// escapeDoubleQuote escapes value for the inside of a double-quoted
// string: the quote itself, the escape character, and the format's
// documented escape set (e.g. `$` in bash and fish).
func escapeDoubleQuote(f formatImpl, value string) string {
	chars := f.EscapingQuoteEscapeChars()
	var b strings.Builder
	for _, r := range value {
		switch {
		case r == '"', r == '\\', chars != nil && chars[r]:
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// luaQuoteWord quotes a word for Lua (as used by cmd-clink snippets).
// Lua identifiers stay bare; anything else is wrapped in double quotes
// with backslash escapes for backslash and quote.
func luaQuoteWord(s string) string {
	if s == "" {
		return `""`
	}
	if isLuaBareword(s) {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// isLuaBareword reports whether s is a valid Lua identifier
// ([A-Za-z_][A-Za-z0-9_]*), which is the only bareword word form.
func isLuaBareword(s string) bool {
	for i, r := range s {
		valid := r == '_' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(i > 0 && r >= '0' && r <= '9')
		if !valid {
			return false
		}
	}
	return true
}

// luaStringEscape escapes the content of a Lua string (without supplying
// the quotes) with backslash escapes for quote, backslash, and newline.
func luaStringEscape(s string) string {
	return luaEscapeInterior(s, '\'')
}

// bareWordRe is the shared conservative bareword list for the formats: a
// word may consist of alphanumeric characters and the static characters
// . _ - + as non-leading characters, plus a leading dash (flags like -n
// or --help are inert single arguments in every supported format).
// Quotes, escapes, expansions
// (` $ { ~ ( ), wordbreaks (: @ = ; | &) and history actives (!) are all
// rejected, including the ones that act above a shell's lexer, so a word
// passing this list stands as a single inert token in unquoted position,
// for every currently supported format. Identifier validity is not
// implied: dot- and dash-containing and digit-leading words are command
// names, not identifiers. Formats may override with a sharper list via
// IsBareWord, e.g. the Lua format which validates the whole identifier rule.
var bareWordRe = regexp.MustCompile(`^[-a-zA-Z0-9_][a-zA-Z0-9._+-]*$`)
