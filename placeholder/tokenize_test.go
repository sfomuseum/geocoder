package placeholder

import (
	"strings"
	"testing"
)

func TestTokenize(t *testing.T) {

	test := []string{
		"St. Louis, MO",
		"北京",
		"New York",
		"São Paulo",
		"Москва",
	}

	for _, s := range test {
		tok := Tokenize(s)
		println("Input:", s)
		println("Tokens:", strings.Join(tok, ", "))
	}
}

func TestNormalize(t *testing.T) {

	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "curly apostrophe folded",
			input: "O’Brien’s Corner",
			want:  "O'Brien's Corner",
		},
		{
			name:  "punctuation collapsed to single space",
			input: "foo---bar...baz!!!",
			want:  "foo bar baz",
		},
		{
			name:  "punctuation only becomes empty",
			input: "---...!!!",
			want:  "",
		},
		{
			name:  "invalid utf8 idempotent",
			input: "\xf5ٷ",
			want:  Normalize(Normalize("\xf5ٷ")),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Normalize(tc.input)

			if got != tc.want {
				t.Fatalf("Normalize(%q) = %q, want %q", tc.input, got, tc.want)
			}

			twice := Normalize(got)

			if twice != got {
				t.Fatalf("Normalize not idempotent for %q: once=%q twice=%q", tc.input, got, twice)
			}
		})
	}

	empty_tokens := Tokenize("   ---   ")

	if len(empty_tokens) != 0 {
		t.Fatalf("Expected 0 tokens for punctuation/whitespace input, got %v", empty_tokens)
	}
}
