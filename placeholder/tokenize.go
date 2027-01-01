package placeholder // or your own package name

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func normalizeNFKC(s string) string {
	return norm.NFKC.String(s)
}

// Characters that are written from “major to minor” (Arabic, Hebrew,
// Chinese, Cyrillic, etc.).  The regex contains the **real
// Unicode characters**, not escape sequences.
var majorMinor = regexp.MustCompile(`[\x{0591}-\x{07FF}\x{1100}-\x{11FF}\x{3130}-\x{318F}\x{A960}-\x{A97F}\x{AC00}-\x{D7AF}\x{D7B0}-\x{D7FF}\x{0400}-\x{04FF}]`)

// IsASCII reports whether every byte in s is ASCII.
func IsASCII(s string) bool {

	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}

	return true
}

// Normalize normalises an arbitrary string for tokenisation.  The
// normalisation pipeline includes:
//
//  1. Fast-path skipping UTF-8 validation and NFKC for pure ASCII strings
//  2. Replacing invalid UTF-8 byte sequences with U+FFFD (non-ASCII only)
//  3. NFKC Unicode normalisation (non-ASCII only)
//  4. Replacing punctuation with spaces and folding curly apostrophes ('’' → '\'')
//  5. Collapsing repeated whitespace and trimming leading/trailing spaces
//
// The function is idempotent for all byte sequences – calling it repeatedly
// yields the exact same result – and is suitable for use with any Unicode text.
func Normalize(input string) string {

	// 1-3. For non-ASCII strings, sanitize invalid UTF-8 before NFKC so the
	//      replacement rune is present on the first pass; otherwise
	//      norm.NFKC.String can defer decomposition of adjacent runes
	//      (e.g. "\xf5ٷ") until a second call. Pure ASCII is already valid
	//      UTF-8 and NFKC-canonical.
	if !IsASCII(input) {
		input = strings.ToValidUTF8(input, "\uFFFD")
		input = normalizeNFKC(input)
	}

	// 3. Replace punctuation with spaces while preserving apostrophes. Curly
	//    apostrophes (U+2019) are folded to straight ASCII apostrophes (U+0027)
	//    so names entered with typographic quotes match plain-text queries.
	input = strings.Map(func(r rune) rune {
		if r == '’' {
			return '\''
		}
		if r == '\'' {
			return r
		}
		if unicode.IsPunct(r) {
			return ' '
		}
		return r
	}, input)

	// 4. Collapse runs of whitespace (including spaces just introduced by
	//    punctuation replacement) and trim the edges so output is canonical
	//    and Normalize(Normalize(s)) == Normalize(s).
	input = strings.Join(strings.Fields(input), " ")

	return input
}

// Tokenize splits a string into a slice of lower‑case tokens suitable
// for full‑text search.  It first normalises the input, removes
// punctuation, splits on whitespace, and, for strings that start
// with a "major‑minor" character class (e.g. Arabic, Cyrillic),
// reverses the token order to optimise SQLite FTS5 ranking.
func Tokenize(input string) []string {

	input = Normalize(input)

	fields := strings.Fields(input)

	if len(fields) == 0 {
		return []string{}
	}

	tokens := make([]string, len(fields))

	for i, t := range fields {
		tokens[i] = strings.ToLower(t)
	}

	if len(tokens) > 0 && majorMinor.MatchString(tokens[0]) {
		for i, j := 0, len(tokens)-1; i < j; i, j = i+1, j-1 {
			tokens[i], tokens[j] = tokens[j], tokens[i]
		}
	}

	return tokens
}
