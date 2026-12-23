package shlex

import "testing"

// Quote() must produce a string that splits back into exactly one
// inert token (word or operator) equal to the input, for every format.
// COMP_WORDBREAKS is pinned so the bash classifier is deterministic.
// Words containing \n or \r are excluded where the format's encoder
// cannot express them as a single token (documented lexer limitations).
func TestQuoteRoundtrip(t *testing.T) {
	t.Setenv("COMP_WORDBREAKS", `"'@><=;|&(:`)
	words := []string{
		``,
		`abc`,
		`a.b`,
		`a-b_c+d`,
		`-n`,
		`/a/b`,
		`2+2`,
		`a;b`,
		`a|b`,
		`|`,
		`a*b`,
		`a?b`,
		`a$b`,
		`(a)`,
		`[a]`,
		`{a}`,
		`a<b`,
		`a>b`,
		`a&b`,
		`a=b`,
		`a@b`,
		`a:b`,
		`a~b`,
		`#a`,
		`a#b`,
		`!a`,
		`,a`,
		`a,`,
		`a,b`,
		`%VAR%`,
		`a b`,
		"a\tb",
		`a'b`,
		`a"b`,
		`a\b`,
		"a\nb",
		"a\rb",
	}
	// formats whose QuoteWord cannot express \n/\r as a single token
	newlineLimited := map[Format]bool{
		Lua:   true, // the lexer does not unescape \n, the value differs
		Xonsh: true, // the lexer does not unescape \n, the value differs
		Bash:  true, // newline close/reopen sequence is one word, three tokens
		Zsh:   true,
		Oil:   true,
	}
	formats := []Format{Bash, Cmd, Elvish, Fish, Hilbish, Lua, Nushell, Oil, Powershell, Tcsh, Xonsh, Zsh}
	for _, format := range formats {
		for _, word := range words {
			if newlineLimited[format] && (word == "a\nb" || word == "a\rb") {
				continue
			}
			quoted := Quote(word, format)
			tokens, err := Split(quoted, format)
			if err != nil {
				t.Errorf("Quote(%#v, %s) = %#v, Split failed: %v", word, format, quoted, err)
				continue
			}
			// a zero-span empty word token is an artifact of a
			// trailing operator, not a separate word
			var main *Token
			count := 0
			for i := range tokens {
				tk := tokens[i]
				if tk.Span.Start == tk.Span.End && tk.Value == "" {
					continue
				}
				main = &tokens[i]
				count++
			}
			if count != 1 || main == nil {
				t.Errorf("Quote(%#v, %s) = %#v, Split yields %d tokens: %#v", word, format, quoted, len(tokens), tokens)
				continue
			}
			switch main.Type {
			case WORD_TOKEN, WORDBREAK_TOKEN:
			default:
				t.Errorf("Quote(%#v, %s) = %#v, Split yields %v token: %#v", word, format, quoted, main.Type, *main)
				continue
			}
			if main.Value != word {
				t.Errorf("Quote(%#v, %s) = %#v, Split value %#v != input", word, format, quoted, main.Value)
			}
		}
	}
}
