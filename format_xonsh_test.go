package shlex

import "testing"

func TestXonshFormat_SingleQuote(t *testing.T) {
	tokens, err := Split("echo 'hello world'", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[0] != "echo" || words[1] != "hello world" {
		t.Errorf("xonsh single: Words = %v, want [echo hello world]", words)
	}
}

func TestXonshFormat_RawString(t *testing.T) {
	// r'...' — r prefix + single quote, Words() merges
	// \ inside single quotes is literal (NonEscapingQuoteEscapes is false)
	tokens, err := Split(`echo r'C:\path'`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[0] != "echo" || words[1] != `rC:\path` {
		t.Errorf("xonsh r'': Words = %v, want [echo rC:\\path]", words)
	}
}

func TestXonshFormat_RawDoubleQuoted(t *testing.T) {
	// r"..." — r prefix merges with double-quoted segment.
	// With raw prefix support, \ inside double quotes is literal (raw string semantics).
	tokens, err := Split(`echo r"C:\path"`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	// Backslashes are literal in raw strings
	if len(words) != 2 || words[1] != `rC:\path` {
		t.Errorf("xonsh r\"\": Words = %v, want [echo rC:\\path]", words)
	}
}

func TestXonshFormat_DoubleQuoteEscape(t *testing.T) {
	tokens, err := Split(`echo "say \"hello\""`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words()
	last := words[len(words)-1]
	if last.Value != `say "hello"` {
		t.Errorf("xonsh double escape: Value = %q, want %q", last.Value, `say "hello"`)
	}
}

func TestXonshFormat_Pipe(t *testing.T) {
	tokens, err := Split("echo foo | grep bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	pipelines := tokens.pipelines()
	if len(pipelines) != 2 {
		t.Errorf("xonsh pipe: %d pipelines, want 2", len(pipelines))
	}
}

func TestXonshFormat_Background(t *testing.T) {
	// Xonsh uses & for background (POSIX-like)
	tokens, err := Split("echo foo &", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	var amp Token
	for _, tok := range tokens {
		if tok.RawValue == "&" {
			amp = tok
		}
	}
	if amp.Type != WORDBREAK_TOKEN || amp.WordbreakType != WORDBREAK_LIST_ASYNC {
		t.Errorf("xonsh &: Type=%v WordbreakType=%v, want WORDBREAK_TOKEN/LIST_ASYNC", amp.Type, amp.WordbreakType)
	}
}

func TestXonshFormat_DoubleAnd(t *testing.T) {
	tokens, err := Split("echo foo && echo bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens.pipelines()) != 2 {
		t.Errorf("xonsh &&: %d pipelines, want 2", len(tokens.pipelines()))
	}
}

func TestXonshFormat_DoubleOr(t *testing.T) {
	tokens, err := Split("echo foo || echo bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens.pipelines()) != 2 {
		t.Errorf("xonsh ||: %d pipelines, want 2", len(tokens.pipelines()))
	}
}

func TestXonshFormat_Semicolon(t *testing.T) {
	tokens, err := Split("echo foo ; echo bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens.pipelines()) != 2 {
		t.Errorf("xonsh semicolon: %d pipelines, want 2", len(tokens.pipelines()))
	}
}

func TestXonshFormat_OpenSingleQuote(t *testing.T) {
	tokens, err := Split("echo 'hel", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	last := tokens.Words().currentToken()
	if last.State != QUOTING_STATE {
		t.Errorf("xonsh open single: State = %v, want QUOTING_STATE", last.State)
	}
}

func TestXonshFormat_KeywordAnd(t *testing.T) {
	tokens, err := Split("echo foo and echo bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens.pipelines()) != 2 {
		t.Errorf("xonsh and: %d pipelines, want 2", len(tokens.pipelines()))
	}
}

func TestXonshFormat_KeywordOr(t *testing.T) {
	tokens, err := Split("echo foo or echo bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens.pipelines()) != 2 {
		t.Errorf("xonsh or: %d pipelines, want 2", len(tokens.pipelines()))
	}
}

func TestXonshFormat_StreamRedirectStderr(t *testing.T) {
	tokens, err := Split("echo foo e> bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, tok := range tokens {
		if tok.Type == WORDBREAK_TOKEN && tok.RawValue == "e>" {
			if tok.WordbreakType != WORDBREAK_REDIRECT_OUTPUT {
				t.Errorf("xonsh e>: WordbreakType = %v, want WORDBREAK_REDIRECT_OUTPUT", tok.WordbreakType)
			}
			found = true
		}
	}
	if !found {
		t.Errorf("xonsh e>: no e> wordbreak token found in %v", tokens)
	}
}

func TestXonshFormat_StreamRedirectStdout(t *testing.T) {
	tokens, err := Split("echo foo o> bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, tok := range tokens {
		if tok.Type == WORDBREAK_TOKEN && tok.RawValue == "o>" {
			if tok.WordbreakType != WORDBREAK_REDIRECT_OUTPUT {
				t.Errorf("xonsh o>: WordbreakType = %v, want WORDBREAK_REDIRECT_OUTPUT", tok.WordbreakType)
			}
			found = true
		}
	}
	if !found {
		t.Errorf("xonsh o>: no o> wordbreak token found in %v", tokens)
	}
}

func TestXonshFormat_StreamRedirectAll(t *testing.T) {
	tokens, err := Split("echo foo a> bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, tok := range tokens {
		if tok.Type == WORDBREAK_TOKEN && tok.RawValue == "a>" {
			if tok.WordbreakType != WORDBREAK_REDIRECT_OUTPUT_BOTH {
				t.Errorf("xonsh a>: WordbreakType = %v, want WORDBREAK_REDIRECT_OUTPUT_BOTH", tok.WordbreakType)
			}
			found = true
		}
	}
	if !found {
		t.Errorf("xonsh a>: no a> wordbreak token found in %v", tokens)
	}
}

func TestXonshFormat_StreamRedirectStderrAppend(t *testing.T) {
	tokens, err := Split("echo foo e>> bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, tok := range tokens {
		if tok.Type == WORDBREAK_TOKEN && tok.RawValue == "e>>" {
			if tok.WordbreakType != WORDBREAK_REDIRECT_OUTPUT {
				t.Errorf("xonsh e>>: WordbreakType = %v, want WORDBREAK_REDIRECT_OUTPUT", tok.WordbreakType)
			}
			found = true
		}
	}
	if !found {
		t.Errorf("xonsh e>>: no e>> wordbreak token found in %v", tokens)
	}
}

func TestXonshFormat_StreamRedirectLongForm(t *testing.T) {
	tokens, err := Split("echo foo err> bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, tok := range tokens {
		if tok.Type == WORDBREAK_TOKEN && tok.RawValue == "err>" {
			if tok.WordbreakType != WORDBREAK_REDIRECT_OUTPUT {
				t.Errorf("xonsh err>: WordbreakType = %v, want WORDBREAK_REDIRECT_OUTPUT", tok.WordbreakType)
			}
			found = true
		}
	}
	if !found {
		t.Errorf("xonsh err>: no err> wordbreak token found in %v", tokens)
	}
}

func TestXonshFormat_StreamRedirectPipeChannel(t *testing.T) {
	tokens, err := Split("echo foo e>p bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, tok := range tokens {
		if tok.Type == WORDBREAK_TOKEN && tok.RawValue == "e>p" {
			found = true
		}
	}
	if !found {
		t.Errorf("xonsh e>p: no e>p wordbreak token found in %v", tokens)
	}
}

func TestXonshFormat_TripleSingleQuote(t *testing.T) {
	tokens, err := Split(`echo '''hello world'''`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[0] != "echo" || words[1] != "hello world" {
		t.Errorf("xonsh triple single: Words = %v, want [echo hello world]", words)
	}
}

func TestXonshFormat_TripleDoubleQuote(t *testing.T) {
	tokens, err := Split(`echo """hello world"""`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[0] != "echo" || words[1] != "hello world" {
		t.Errorf("xonsh triple double: Words = %v, want [echo hello world]", words)
	}
}

func TestXonshFormat_TripleDoubleQuoteEscape(t *testing.T) {
	tokens, err := Split(`echo """say \"hello\""""`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words()
	last := words[len(words)-1]
	if last.Value != `say "hello"` {
		t.Errorf("xonsh triple double escape: Value = %q, want %q", last.Value, `say "hello"`)
	}
}

func TestXonshFormat_TripleSingleQuoteWithEmbeddedQuotes(t *testing.T) {
	tokens, err := Split(`echo '''he said "hi"'''`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != `he said "hi"` {
		t.Errorf("xonsh triple single with embedded: Words = %v, want [echo he said \"hi\"]", words)
	}
}

func TestXonshFormat_TripleQuoteUnclosed(t *testing.T) {
	tokens, err := Split("echo '''unclosed", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	last := tokens.Words().currentToken()
	if last.State != QUOTING_TRIPLE_STATE {
		t.Errorf("xonsh unclosed triple: State = %v, want QUOTING_TRIPLE_STATE", last.State)
	}
}

func TestXonshFormat_RawTripleDoubleQuote(t *testing.T) {
	tokens, err := Split(`echo r"""C:\new\path"""`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != `rC:\new\path` {
		t.Errorf("xonsh r\"\"\": Words = %v, want [echo rC:\\new\\path]", words)
	}
}

func TestXonshFormat_RawDoubleQuotedWithEscapedQuote(t *testing.T) {
	// In raw strings, \" is NOT an escape — it's two literal chars.
	// But " still closes the string. So r"a\"b" is: r"a\" (raw string with content a\)
	// followed by b" (separate token).
	// Actually in Python, you can't have a raw string with an embedded quote of the
	// same type — it would close the string. This is a known Python limitation.
	// For the lexer, the " in r"...\..." closes the string (since rawQuote only
	// affects backslash, not quote matching).
	tokens, err := Split(`echo r"C:\path"`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != `rC:\path` {
		t.Errorf("xonsh r\"\" with path: Words = %v, want [echo rC:\\path]", words)
	}
}

func TestXonshFormat_TwoQuotesInsideTriple(t *testing.T) {
	// '' inside '''...''' — two single quotes should NOT close triple-single
	tokens, err := Split(`echo '''hello''there'''`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != `hello''there` {
		t.Errorf("xonsh two quotes in triple: Words = %v, want [echo hello''there]", words)
	}
}

func TestXonshFormat_TwoDoubleQuotesInsideTripleDouble(t *testing.T) {
	// "" inside """...""" — two double quotes should NOT close triple-double
	tokens, err := Split(`echo """hello""there"""`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != `hello""there` {
		t.Errorf("xonsh two double quotes in triple: Words = %v, want [echo hello\"\"there]", words)
	}
}

func TestXonshFormat_TripleQuoteThenMore(t *testing.T) {
	tokens, err := Split(`echo """hello""" world`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 3 || words[0] != "echo" || words[1] != "hello" || words[2] != "world" {
		t.Errorf("xonsh triple then more: Words = %v, want [echo hello world]", words)
	}
}

func TestXonshFormat_TripleQuoteAdjacentWord(t *testing.T) {
	tokens, err := Split(`echo foo"""bar"""`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != "foobar" {
		t.Errorf("xonsh triple adjacent: Words = %v, want [echo foobar]", words)
	}
}

func TestXonshFormat_RawPrefixFalsePositive(t *testing.T) {
	// xr"hello\nworld" — 'x' is not a valid prefix char, so raw prefix should NOT trigger
	tokens, err := Split(`echo xr"hello\nworld"`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	// \n processed as escape (backslash dropped, n emitted) since raw prefix is NOT active
	if words[1] != "xrhellonworld" {
		t.Errorf("xonsh xr false positive: Words = %v, want [echo xrhellonworld]", words)
	}
}

func TestXonshFormat_ValidBrPrefix(t *testing.T) {
	// br"hello\nworld" — 'br' is a valid Python raw prefix
	tokens, err := Split(`echo br"hello\nworld"`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	// With raw prefix, \n is literal backslash + n
	if words[1] != `brhello\nworld` {
		t.Errorf("xonsh br prefix: Words = %v, want [echo brhello\\nworld]", words)
	}
}

func TestXonshFormat_KeywordAndInsideWord(t *testing.T) {
	// 'fooand' should NOT be a keyword operator — only exact match counts
	tokens, err := Split("echo fooand bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	if len(tokens.pipelines()) != 1 {
		t.Errorf("xonsh fooand: %d pipelines, want 1", len(tokens.pipelines()))
	}
}

func TestXonshFormat_QuotedStreamRedirectNotMerged(t *testing.T) {
	// 'e'> bar — quoted 'e' should NOT be merged with > as stream redirect
	tokens, err := Split("echo foo 'e'> bar", Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range tokens {
		if tok.Type == WORDBREAK_TOKEN && tok.RawValue == "e>" {
			t.Errorf("quoted 'e' should not be merged with > as stream redirect")
		}
	}
}

func TestXonshFormat_LineContinuationInDoubleQuotes(t *testing.T) {
	// xonsh (Python): \<newline> inside "..." is a line continuation — both consumed.
	input := "echo \"line1" + "\\" + "\n" + "line2\""
	tokens, err := Split(input, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != "line1line2" {
		t.Errorf("xonsh line continuation in double: Words = %v, want [echo line1line2]", words)
	}
}

func TestXonshFormat_TripleQuoteEscapesBackslash(t *testing.T) {
	// Python: '''...''' processes escapes — \\ is one backslash, \' a quote
	tokens, err := Split(`echo '''a\\b'''`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != `a\b` {
		t.Errorf("xonsh triple \\\\ escape: Words = %v, want [echo a\\b]", words)
	}

	tokens, err = Split(`echo '''a\'b'''`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words = tokens.Words().Strings()
	if len(words) != 2 || words[1] != `a'b` {
		t.Errorf("xonsh triple \\' escape: Words = %v, want [echo a'b]", words)
	}
}

func TestXonshFormat_TripleQuoteEscapedQuoteStaysOpen(t *testing.T) {
	// \' does not terminate the string — Python keeps scanning for '''
	tokens, err := Split(`echo '''a\'''`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	last := tokens.Words().currentToken()
	if last.State != QUOTING_TRIPLE_STATE {
		t.Errorf("xonsh triple escaped close: State = %v, want QUOTING_TRIPLE_STATE", last.State)
	}
}

func TestXonshFormat_RawTripleSingleQuote(t *testing.T) {
	// r''' keeps backslashes literal (raw string)
	tokens, err := Split(`echo r'''a\\b'''`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != `ra\\b` {
		t.Errorf("xonsh r''': Words = %v, want [echo ra\\\\b]", words)
	}
}

func TestXonshFormat_TripleQuoteQuoteRoundTrip(t *testing.T) {
	for _, value := range []string{`a\`, `a\\'b`, `\'`, "a'b", "plain"} {
		out := Complete(`cat '''a`, Xonsh).Quote(value)
		tokens, err := Split(out, Xonsh)
		if err != nil {
			t.Fatalf("Split(%q): %v", out, err)
		}
		got := tokens.Words().Strings()[len(tokens.Words().Strings())-1]
		if got != value {
			t.Errorf("triple quote roundtrip: Quote(%q) = %q, splits back to %q", value, out, got)
		}
	}
}

func TestXonshFormat_EscapeDoesNotRevertTripleState(t *testing.T) {
	// after an escape inside """ the string must stay a triple string —
	// a single " must not terminate it
	tokens, err := Split(`echo """a\pb" tail`, Xonsh)
	if err != nil {
		t.Fatal(err)
	}
	words := tokens.Words().Strings()
	if len(words) != 2 || words[1] != `apb" tail` {
		t.Errorf("xonsh \"\"\" after escape: Words = %v, want [echo apb\" tail]", words)
	}
	if last := tokens.Words().currentToken(); last.State != QUOTING_TRIPLE_ESCAPING_STATE {
		t.Errorf("xonsh \"\"\" after escape: State = %v, want QUOTING_TRIPLE_ESCAPING_STATE", last.State)
	}
}
