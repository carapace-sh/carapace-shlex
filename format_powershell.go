package shlex

import (
	"regexp"
	"strings"
)

// powershellFormat implements Format for PowerShell lexing.
// Key differences from bash:
//   - Backtick (`) is the escape character, not backslash (\)
//   - ” inside single quotes → literal ' (doubled quote)
//   - "" inside double quotes → literal " (doubled quote)
//   - No single-quote-as-quote for outer quote pairs in the POSIX sense;
//     both ' and " are quote chars
//   - Backtick + newline is line continuation (consumed, not part of word)
//   - Block comments <# ... #> (multi-line)
//   - --% stop-parsing token (raw mode for remainder of line)
//   - Stream redirects: 2>, 2>>, 2>&1, 1>&2, *>, *>> (merged in PostProcess)
//   - Here-strings (@'...'@, @"..."@) are deferred
type powershellFormat struct{}

func (powershellFormat) Classifier() tokenClassifier {
	t := tokenClassifier{}
	t.addRuneClass(spaceRunes, spaceRuneClass)
	// PowerShell terminates single-quoted strings on the typographic
	// single-quote class and double-quoted strings on the typographic
	// double-quote class, regardless of which class member opened them
	// (verified against the PowerShell 7.7.1 parser); doubling any two
	// members of a class escapes one, and each class is inert inside the
	// other quote kind
	t.addRuneClass(`"“”„`, escapingQuoteRuneClass)
	t.addRuneClass(`'‘’‚‛`, nonEscapingQuoteRuneClass)
	// PowerShell: backtick is the escape character, not backslash
	t.addRuneClass("`", escapeRuneClass)
	t.addRuneClass(commentRunes, commentRuneClass)

	// PowerShell operators: |, ;, >, >>, &&, ||, &
	// Note: & is the call operator, not a background operator
	// ( and ) are subexpression/substitution delimiters
	t.addWordbreaks("|;&><()")
	return t
}

func (powershellFormat) ClassifyOperator(raw string) WordbreakType {
	switch raw {
	case "|":
		return WORDBREAK_PIPE
	case ";":
		return WORDBREAK_LIST_SEQUENTIAL
	case ">", ">>":
		return WORDBREAK_REDIRECT_OUTPUT
	case "<":
		return WORDBREAK_REDIRECT_INPUT
	case "&&":
		return WORDBREAK_LIST_AND
	case "||":
		return WORDBREAK_LIST_OR
	case "&":
		return WORDBREAK_UNKNOWN // call operator, not a list operator
	default:
		return WORDBREAK_UNKNOWN
	}
}

func (powershellFormat) KeywordOperators() map[string]WordbreakType { return nil }

func (powershellFormat) NonEscapingQuoteEscapes() bool           { return true } // '' → '
func (powershellFormat) NonEscapingQuoteBackslashEscapes() bool  { return false }
func (powershellFormat) EscapeNotBareword() bool                 { return true }
func (powershellFormat) EscapeNotInEscapingQuote() bool          { return false }
func (powershellFormat) EscapingQuoteEscapeChars() map[rune]bool { return nil }
func (powershellFormat) QuoteWord(s string) string               { return powershellQuoteWord(s) }
func (powershellFormat) TripleQuoteSupport() bool                { return false }
func (powershellFormat) RawPrefixSupport() bool                  { return false }

// IsLineContinuation implements lineContinuationEscaper. PowerShell's
// backtick followed by \n or \r is a line continuation — the sequence is
// consumed and the word continues on the next line.
func (powershellFormat) IsLineContinuation(r rune) bool {
	return r == '\n' || r == '\r'
}

// BlockCommentOpener implements blockCommenter. PowerShell supports
// multi-line block comments delimited by <# and #>.
func (powershellFormat) BlockCommentOpener() string { return "<#" }

// BlockCommentCloser implements blockCommenter.
func (powershellFormat) BlockCommentCloser() string { return "#>" }

// StopParsingWord implements stopParsingToken. PowerShell's --% token
// stops PowerShell from interpreting subsequent input.
func (powershellFormat) StopParsingWord() string { return "--%" }

// PostProcess merges PowerShell stream-redirect operators. The tokenizer
// produces e.g. `2` as a WORD_TOKEN and `>` (or `>>`) as a WORDBREAK_TOKEN.
// This step detects adjacent word+wordbreak sequences like `2>`, `2>>`,
// `2>&1`, `1>&2`, `*>`, `*>>` and reclassifies them as single
// WORDBREAK_TOKENs with the appropriate WordbreakType.
func (powershellFormat) PostProcess(tokens TokenSlice) TokenSlice {
	result := make(TokenSlice, 0, len(tokens))
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]

		// Look for bare WORD_TOKEN (digit or *) immediately followed by
		// WORDBREAK_TOKEN starting with '>' (redirect operator)
		if t.Type == WORD_TOKEN && t.Value == t.RawValue && i+1 < len(tokens) {
			next := tokens[i+1]
			if next.Type == WORDBREAK_TOKEN && next.adjoins(t) &&
				next.WordbreakType.IsRedirect() && len(next.RawValue) > 0 && next.RawValue[0] == '>' {
				// Check if the word is a valid stream number or *
				if t.Value == "*" || (len(t.Value) == 1 && t.Value[0] >= '1' && t.Value[0] <= '6') {
					// Check for merging redirect: next token after > is &N
					// e.g. 2>&1 — the & and digit are separate wordbreak/word tokens
					wbType := next.WordbreakType
					mergedRaw := t.RawValue + next.RawValue
					mergedVal := t.Value + next.Value
					mergedSpan := Span{Start: t.Span.Start, End: next.Span.End}

					// Check for &N pattern (stream merge) in the token after next
					if i+2 < len(tokens) && tokens[i+2].Type == WORDBREAK_TOKEN &&
						tokens[i+2].Value == "&" && tokens[i+2].adjoins(next) {
						if i+3 < len(tokens) && tokens[i+3].Type == WORD_TOKEN &&
							tokens[i+3].Value == tokens[i+3].RawValue &&
							tokens[i+3].adjoins(tokens[i+2]) &&
							len(tokens[i+3].Value) == 1 &&
							(tokens[i+3].Value[0] == '1' || tokens[i+3].Value[0] == '2') {
							// 2>&1 pattern — merge all four tokens
							mergedRaw += tokens[i+2].RawValue + tokens[i+3].RawValue
							mergedVal += tokens[i+2].Value + tokens[i+3].Value
							mergedSpan.End = tokens[i+3].Span.End
							wbType = WORDBREAK_REDIRECT_OUTPUT_BOTH
							merged := Token{
								Type:          WORDBREAK_TOKEN,
								Value:         mergedVal,
								RawValue:      mergedRaw,
								Span:          mergedSpan,
								State:         tokens[i+3].State,
								WordbreakType: wbType,
							}
							result = append(result, merged)
							i += 3
							continue
						}
					}

					merged := Token{
						Type:          WORDBREAK_TOKEN,
						Value:         mergedVal,
						RawValue:      mergedRaw,
						Span:          mergedSpan,
						State:         next.State,
						WordbreakType: wbType,
					}
					result = append(result, merged)
					i += 1
					continue
				}
			}
		}

		result = append(result, t)
	}

	// Second pass: merge $ + ( into substitution opener and reclassify ) as closer
	final := make(TokenSlice, 0, len(result))
	for i := 0; i < len(result); i++ {
		t := result[i]
		// Detect $ + ( adjacency → merge into WORDBREAK_SUBSTITUTION_OPEN
		if t.Type == WORD_TOKEN && t.Value == "$" && i+1 < len(result) {
			next := result[i+1]
			if next.Type == WORDBREAK_TOKEN && next.Value == "(" && t.adjoins(next) {
				merged := Token{
					Type:          WORDBREAK_TOKEN,
					Value:         "$(",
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

// powershellNumericWordRe matches digit-leading words that PowerShell
// evaluates to a different value standalone (e.g. 0x1f -> 31, 2e3 -> 2000,
// 2kb -> 2048, 2l -> 2, 2us -> 2, trailing 2. -> 2). Words rendering as
// their own value (42, 2.5) are not matched.
var powershellNumericWordRe = regexp.MustCompile(
	`^0[xX][0-9a-fA-F_]+$` +
		`|^0[bB][01_]+$` +
		`|[0-9][0-9_]*(\.[0-9_]*)?[eE][0-9]+$` +
		`|^[0-9][0-9_]*\.$` +
		`|(?i)^[0-9][0-9_]*(\.[0-9_]*)?(l|u|ul|d|kb|mb|gb|tb|pb|us)$`,
)

func (powershellFormat) IsBareWord(s string) bool {
	// digit-leading words with operator runes are arithmetic in
	// PowerShell command position (2+2 computes 4), so they are not inert
	if s != "" && s[0] >= '0' && s[0] <= '9' && strings.ContainsAny(s, "+-*/%") {
		return false
	}
	return !powershellNumericWordRe.MatchString(s) && bareWordRe.MatchString(s)
}
