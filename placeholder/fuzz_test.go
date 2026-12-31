package placeholder

import (
	"strings"
	"testing"
)

// FuzzNormalizeAndTokenize verifies stability and edge-case invariants for
// Normalize and Tokenize on arbitrary byte sequences, including malformed
// UTF-8, punctuation, apostrophes, combining marks, and RTL/CJK/Cyrillic text.
//
// For every fuzzed input, the test asserts:
//
//  1. Neither Normalize nor Tokenize panics.
//  2. Normalize is idempotent for all inputs, including invalid UTF-8.
//  3. Normalize leaves no curly apostrophes ('’') or repeated spaces ("  ").
//  4. Tokenize never returns an empty-string token.
//
// Run directly with:
//
//	go test -fuzz=FuzzNormalizeAndTokenize -fuzztime=10s ./placeholder
func FuzzNormalizeAndTokenize(f *testing.F) {

	seeds := []string{
		"",
		"   \t\n  ",
		"San Francisco",
		"O'Brien’s Corner",
		"foo---bar...baz",
		"São\u202fPaulo",
		"Москва",
		"بروکلین",
		"مُحَمَّد",
		"e\u0301cole",
		"サンフランシスコ",
		"---...!!!",
		"a:b=c",
		"\xf5ٷ",
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {

		once := Normalize(input)
		twice := Normalize(once)

		if twice != once {
			t.Fatalf("Normalize is not idempotent for %q: once=%q twice=%q", input, once, twice)
		}

		if strings.ContainsRune(once, '’') {
			t.Fatalf("Normalize(%q) retained curly apostrophe: %q", input, once)
		}

		if strings.Contains(once, "  ") {
			t.Fatalf("Normalize(%q) retained repeated spaces: %q", input, once)
		}

		tokens := Tokenize(input)

		for i, tok := range tokens {
			if tok == "" {
				t.Fatalf("Tokenize(%q) returned empty token at index %d: %v", input, i, tokens)
			}
		}
	})
}
