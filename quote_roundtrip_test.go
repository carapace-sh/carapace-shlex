package shlex

import "testing"

// Quote() must produce a string that splits back into exactly one inert
// argument word (operator-adjacency merged, the Tokens.Words() view) or a
// single operator token equal to the input, for every format.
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
		`--bool=false`,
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
			// trailing operator, not a separate word; COMP_WORDBREAKS
			// glue like = splits the raw token stream but not the
			// argument, so the contract is judged on the Words() view
			words := tokens.Words()
			if len(words) != 1 {
				t.Errorf("Quote(%#v, %s) = %#v, Split yields %d words: %#v", word, format, quoted, len(words), words)
				continue
			}
			switch words[0].Type {
			case WORD_TOKEN, WORDBREAK_TOKEN:
			default:
				t.Errorf("Quote(%#v, %s) = %#v, Split yields %v word: %#v", word, format, quoted, words[0].Type, words[0])
				continue
			}
			if words[0].Value != word {
				t.Errorf("Quote(%#v, %s) = %#v, Split value %#v != input", word, format, quoted, words[0].Value)
			}
		}
	}
}

// COMP_WORDBREAKS characters like =, : and @ glue word fragments into
// one argument, so assignment-style words stay bare for the POSIX
// formats. Operators and leading/trailing wordbreaks still require
// quoting, and tcsh/fish lex these words as single tokens already.
func TestQuoteWordbreakGlue(t *testing.T) {
	t.Setenv("COMP_WORDBREAKS", `"'@><=;|&(:`)
	for _, format := range []Format{Bash, Zsh, Oil} {
		for _, word := range []string{"a=b", "--bool=false", "a:b", "a@b", "PATH=a:b", "user@host"} {
			if got := Quote(word, format); got != word {
				t.Errorf("Quote(%#v, %s) = %#v, want bare %q", word, format, got, word)
			}
		}
		for _, word := range []string{"a;b", "a|b", "a&b", "a<b", "(a)", "a;;b", "=b", "b="} {
			quoted := Quote(word, format)
			if quoted == word {
				t.Errorf("Quote(%#v, %s) = %#v, want quoted", word, format, quoted)
				continue
			}
			tokens, err := Split(quoted, format)
			if err != nil {
				t.Errorf("Quote(%#v, %s) = %#v, Split failed: %v", word, format, quoted, err)
				continue
			}
			words := tokens.Words().Strings()
			if len(words) != 1 || words[0] != word {
				t.Errorf("Quote(%#v, %s) = %#v, Split words %#v != [input]", word, format, quoted, words)
			}
		}
	}
	for _, format := range []Format{Tcsh, Fish} {
		for _, word := range []string{"a=b", "a:b", "a@b"} {
			if got := Quote(word, format); got != word {
				t.Errorf("Quote(%#v, %s) = %#v, want bare %q", word, format, got, word)
			}
		}
	}
	// leading-dash words are inert flag-shaped arguments for the formats
	// gating QuoteWord on their bareword rule
	for _, format := range []Format{Xonsh, Hilbish} {
		for _, word := range []string{"--help", "-n", "-", "a-b"} {
			if got := Quote(word, format); got != word {
				t.Errorf("Quote(%#v, %s) = %#v, want bare %q", word, format, got, word)
			}
		}
	}
	// xonsh keeps COMP_WORDBREAKS-glued words bare like the POSIX formats
	for _, word := range []string{"a=b", "a:b", "--help=x", "-a="} {
		if got := Quote(word, Xonsh); got != word {
			t.Errorf("Quote(%#v, Xonsh) = %#v, want bare %q", word, got, word)
		}
	}
	// digit-leading numeric expressions silently evaluate in xonsh
	for _, word := range []string{"2+2", "0x1f", "2e3", "2."} {
		quoted := Quote(word, Xonsh)
		if quoted == word {
			t.Errorf("Quote(%#v, Xonsh) = %#v, want quoted", word, quoted)
			continue
		}
		tokens, err := Split(quoted, Xonsh)
		if err != nil {
			t.Errorf("Quote(%#v, Xonsh) = %#v, Split failed: %v", word, quoted, err)
			continue
		}
		words := tokens.Words().Strings()
		if len(words) != 1 || words[0] != word {
			t.Errorf("Quote(%#v, Xonsh) = %#v, Split words %#v != [input]", word, quoted, words)
		}
	}
}
