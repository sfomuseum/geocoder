package tgn

import (
	"testing"
)

func TestTgnToEdtfYear(t *testing.T) {

	cases := []struct {
		input    int
		expected string
		want_err bool
	}{
		{
			input:    -44,
			expected: "-0043",
			want_err: false,
		},
		{
			input:    -1,
			expected: "-0000",
			want_err: false,
		},
		{
			input:    0,
			expected: "",
			want_err: true,
		},
		{
			input:    1,
			expected: "0001",
			want_err: false,
		},
		{
			input:    2026,
			expected: "2026",
			want_err: false,
		},
	}

	for _, tc := range cases {
		got, err := TgnToEdtfYear(tc.input)

		if tc.want_err {
			if err == nil {
				t.Fatalf("Expected error for input %d, got nil", tc.input)
			}

			continue
		}

		if err != nil {
			t.Fatalf("Unexpected error for input %d, %v", tc.input, err)
		}

		if got != tc.expected {
			t.Fatalf("For input %d, expected '%s', got '%s'", tc.input, tc.expected, got)
		}
	}
}
