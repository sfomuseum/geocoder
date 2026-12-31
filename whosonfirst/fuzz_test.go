package whosonfirst

import (
	"testing"
)

// FuzzParseLangTag verifies that ParseLangTag handles arbitrary language tag
// strings without panicking and produces consistent results when served from
// its internal sync.Map cache.
//
// For every fuzzed input, it calls ParseLangTag twice and asserts that the
// returned language code, private-use tag, and error presence match.
//
// Run directly with:
//
//	go test -fuzz=FuzzParseLangTag -fuzztime=10s ./whosonfirst
func FuzzParseLangTag(f *testing.F) {

	seeds := []string{
		"",
		"eng",
		"eng-x-preferred",
		"eng_x_preferred",
		"eng_x_concordance",
		"und",
		"zh-Hans-CN",
		"a_x_b_x_c",
		"---",
		"invalid tag",
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {

		// Clear cache entry on exit so long fuzz runs do not grow langtag_map without bound.
		defer langtag_map.Delete(input)

		lang1, tag1, err1 := ParseLangTag(input)
		lang2, tag2, err2 := ParseLangTag(input)

		if (err1 == nil) != (err2 == nil) {
			t.Fatalf("Inconsistent error presence for %q: first=%v second=%v", input, err1, err2)
		}

		if lang1 != lang2 || tag1 != tag2 {
			t.Fatalf("Inconsistent cached parse for %q: first=(%q,%q) second=(%q,%q)", input, lang1, tag1, lang2, tag2)
		}
	})
}
