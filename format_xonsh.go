package shlex

import (
	"regexp"
	"strings"
)

// xonshFormat implements Format for xonsh lexing.
// Xonsh is a Python/shell hybrid. For lexing purposes:
//   - Standard single/double quotes work like bash
//   - Prefix strings (r'...', f'...', p'...', b'...') work because the
//     prefix is a word char and Words() merges the segments
//   - Triple-quotes (”'...”', """...""") detected via 2-rune lookahead
//   - Raw strings (r"...", r"""...""") suppress escape processing in double quotes
//   - Shell operators: |, >, >>, <, ;, &&, ||, &
//   - Keyword operators: and, or (bare words with surrounding whitespace)
//   - Stream redirect operators: e>, e>>, o>, o>>, a>, a>>, err>, out>, all>,
//     and pipe-channel variants (e>p, o>p, a>p) handled in PostProcess
//   - \ is the escape char (Python rules inside quotes, literal in raw strings)
type xonshFormat struct{}

func (xonshFormat) Classifier() tokenClassifier {
	t := newBaseClassifier(escapeRunes)
	// Xonsh operators: |, >, >>, <, ;, &&, ||, &
	// ( and ) are subprocess/eval delimiters
	t.addWordbreaks("|<>&;()")
	return t
}

func (xonshFormat) ClassifyOperator(raw string) WordbreakType {
	return bashWordbreakType(raw) // xonsh uses POSIX operators
}

func (xonshFormat) KeywordOperators() map[string]WordbreakType {
	return map[string]WordbreakType{
		"and": WORDBREAK_LIST_AND,
		"or":  WORDBREAK_LIST_OR,
	}
}

func (xonshFormat) NonEscapingQuoteEscapes() bool           { return false }
func (xonshFormat) NonEscapingQuoteBackslashEscapes() bool  { return true } // \' and \\ inside single quotes (Python syntax)
func (xonshFormat) EscapeNotBareword() bool                 { return true }
func (xonshFormat) EscapeNotInEscapingQuote() bool          { return false }
func (xonshFormat) EscapingQuoteEscapeChars() map[rune]bool { return nil }
func (xonshFormat) QuoteWord(s string) string               { return xonshQuoteWord(s) }
func (xonshFormat) TripleQuoteSupport() bool                { return true }
func (xonshFormat) TripleQuoteEscapes() bool                { return true } // Python: '''...''' processes escapes
func (xonshFormat) RawPrefixSupport() bool                  { return true }

// QuoteInsertion implements quoteInserter. Inside single quotes a raw
// newline is a syntax error in a Python string literal, so the full
// xonshStringEscape rules apply instead of the backslash/quote default.
func (xonshFormat) QuoteInsertion(state LexerState, value string) string {
	if state == QUOTING_STATE {
		return `'` + xonshStringEscape(value) + `'`
	}
	return quoteInsertionDefault(xonshFormat{}, state, value)
}

// IsLineContinuation implements lineContinuationEscaper. Xonsh (Python)
// treats backslash followed by \n or \r as a line continuation inside
// string literals and outside quotes.
func (xonshFormat) IsLineContinuation(r rune) bool {
	return r == '\n' || r == '\r'
}

// xonshStreamRedirects maps the word portion of xonsh stream-redirect
// operators (the part before > or <) to their WordbreakType. The PostProcess
// step merges these with a following > or < wordbreak token.
// See xonsh _REDIR_REGEX: (o(?:ut)?|e(?:rr)?|a(?:ll)?|&?\d?)(>?>|<)(...)
var xonshStreamRedirects = map[string]WordbreakType{
	"e":   WORDBREAK_REDIRECT_OUTPUT,
	"err": WORDBREAK_REDIRECT_OUTPUT,
	"o":   WORDBREAK_REDIRECT_OUTPUT,
	"out": WORDBREAK_REDIRECT_OUTPUT,
	"a":   WORDBREAK_REDIRECT_OUTPUT_BOTH,
	"all": WORDBREAK_REDIRECT_OUTPUT_BOTH,
}

// PostProcess merges xonsh stream-redirect operators. The tokenizer produces
// e.g. `e` as a WORD_TOKEN and `>` (or `>>`) as a WORDBREAK_TOKEN because the
// rune-classifier only handles single-rune word breaks. This step detects
// adjacent word+wordbreak sequences like `e>`, `o>>`, `a>`, `err>`, `out>`
// and reclassifies them as single WORDBREAK_TOKENs with the appropriate
// WordbreakType. Also handles the pipe-channel variants `e>p`, `o>p`, `a>p`.
func (xonshFormat) PostProcess(tokens TokenSlice) TokenSlice {
	result := make(TokenSlice, 0, len(tokens))
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]

		// Look for bare WORD_TOKEN immediately followed by WORDBREAK_TOKEN
		// starting with '>' or '<'. Only merge bare words (Value == RawValue)
		// — quoted words like 'e' or "out" are string literals, not operators.
		if t.Type == WORD_TOKEN && t.Value == t.RawValue && i+1 < len(tokens) {
			next := tokens[i+1]
			if next.Type == WORDBREAK_TOKEN && next.adjoins(t) && len(next.RawValue) > 0 &&
				(next.RawValue[0] == '>' || next.RawValue[0] == '<') {
				if wbType, ok := xonshStreamRedirects[t.Value]; ok {
					merged := Token{
						Type:          WORDBREAK_TOKEN,
						Value:         t.Value + next.Value,
						RawValue:      t.RawValue + next.RawValue,
						Span:          Span{Start: t.Span.Start, End: next.Span.End},
						State:         next.State,
						WordbreakType: wbType,
					}

					// Check for pipe-channel suffix: e>p, o>p, a>p
					// The 'p' would be a separate adjacent WORD_TOKEN
					if i+2 < len(tokens) {
						afterNext := tokens[i+2]
						if afterNext.Type == WORD_TOKEN && afterNext.Value == "p" &&
							afterNext.Value == afterNext.RawValue && afterNext.adjoins(next) {
							merged.Value += "p"
							merged.RawValue += "p"
							merged.Span.End = afterNext.Span.End
							result = append(result, merged)
							i += 2
							continue
						}
					}

					result = append(result, merged)
					i += 1
					continue
				}
			}
		}

		result = append(result, t)
	}

	// Second pass: merge $/@ + ( into substitution opener and reclassify ) as closer
	final := make(TokenSlice, 0, len(result))
	for i := 0; i < len(result); i++ {
		t := result[i]
		// Detect $ + ( or @ + ( adjacency → merge into WORDBREAK_SUBSTITUTION_OPEN
		if t.Type == WORD_TOKEN && (t.Value == "$" || t.Value == "@") && i+1 < len(result) {
			next := result[i+1]
			if next.Type == WORDBREAK_TOKEN && next.Value == "(" && t.adjoins(next) {
				merged := Token{
					Type:          WORDBREAK_TOKEN,
					Value:         t.Value + "(",
					RawValue:      t.RawValue + next.RawValue,
					Span:          Span{Start: t.Span.Start, End: next.Span.End},
					State:         next.State,
					WordbreakType: WORDBREAK_SUBSTITUTION_OPEN,
				}
				final = append(final, merged)
				i++
				continue
			}
		}
		// Reclassify standalone ( as substitution opener
		if t.Type == WORDBREAK_TOKEN && t.Value == "(" {
			t.WordbreakType = WORDBREAK_SUBSTITUTION_OPEN
		}
		// Reclassify ) as substitution closer
		if t.Type == WORDBREAK_TOKEN && t.Value == ")" {
			t.WordbreakType = WORDBREAK_SUBSTITUTION_CLOSE
		}
		final = append(final, t)
	}
	return final
}

// Variable implements variableExpander. Xonsh strings are Python
// literals, so `$` expands only in barewords; both `$name` and the
// expression form `${name` exist.
func (xonshFormat) Variable(word Token) (Variable, bool) {
	return variableRef(word, variableRules{
		brace:           true,
		expands:         func(state LexerState) bool { return state == IN_WORD_STATE },
		barewordEscapes: true,
		nameStart:       isPosixNameStart,
		nameRune:        isPosixNameRune,
	})
}

// xonshNumericWordRe matches digit-leading words that Python evaluates
// silently in xonsh (e.g. 0x1f -> 31, 1_000, 2. -> 2.0, 2e3 -> 2000.0,
// plain 42 -> 42). Words that fail to parse stay inert in subprocess mode.
var xonshNumericWordRe = regexp.MustCompile(
	`^0[xX][0-9a-fA-F_]+$` +
		`|^0[oO][0-7_]+$` +
		`|^0[bB][01_]+$` +
		`|^[0-9][0-9_]*\.?[0-9_]*([eE][0-9]+)?$`,
)

func (xonshFormat) IsBareWord(s string) bool {
	// digit-leading words with operator runes or numeric literal shape are
	// valid Python expressions and evaluate in xonsh (e.g. 2+2 silently
	// computes), so they are not inert
	if s != "" && s[0] >= '0' && s[0] <= '9' &&
		(strings.ContainsAny(s, "+-*/%") || xonshNumericWordRe.MatchString(s)) {
		return false
	}
	return bareWordRe.MatchString(s)
}
