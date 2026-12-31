package coarse

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/aaronland/go-pagination/countable"
)

// FuzzPrepareQueryFTS5 verifies that arbitrary query strings passed through
// SQLGeocoder.prepareQuery never produce invalid SQLite FTS5 MATCH syntax or
// cause SQLGeocoder.Query to panic.
//
// The test initializes a single in-memory SQLite database containing a minimal
// fixture before entering the fuzz loop so iterations remain fast. For every
// fuzzed input, it checks two properties:
//
//  1. When prepareQuery returns a non-empty string, executing a Query whose
//     query meets min_query_length (in runes) must not return an FTS5 syntax
//     error ("fts5: syntax error").
//  2. Query must never panic on malformed UTF-8, punctuation, quotes,
//     apostrophes, or FTS5 operators (AND, OR, NOT, NEAR, *, ^).
//
// Run directly with:
//
//	go test -fuzz=FuzzPrepareQueryFTS5 -fuzztime=10s ./coarse
func FuzzPrepareQueryFTS5(f *testing.F) {

	ctx := context.Background()

	db, err := testCreateDatabase(ctx, "../fixtures/sf-coarse.json")

	if err != nil {
		f.Fatalf("Failed to create fuzz database, %v", err)
	}

	defer db.Close()

	sql_gc := db.(*SQLGeocoder)

	pg_opts, err := countable.NewCountableOptions()

	if err != nil {
		f.Fatalf("Failed to create pagination options, %v", err)
	}

	seeds := []string{
		"",
		"   ",
		"SF",
		"San Francisco",
		"O'Brien",
		"O’Brien’s",
		"L'Haÿ-les-Roses",
		"مُحَمَّد",
		"e\u0301cole",
		"サンフランシスコ",
		"بروکلین",
		"wof:id=85922583",
		`gn:id="123"*OR(4)`,
		"foo AND OR NOT NEAR * ^ \" ' ’",
		"'''",
		"a:b=c",
		"京",
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {

		prepared := sql_gc.prepareQuery(input)

		if prepared == "" {
			return
		}

		if utf8.RuneCountInString(input) < sql_gc.min_query_length {
			return
		}

		if utf8.RuneCountInString(prepared) < sql_gc.min_query_length {
			return
		}

		req := &QueryRequest{
			Query: input,
		}

		_, _, err := db.Query(ctx, req, pg_opts)

		if err == nil {
			return
		}

		msg := strings.ToLower(err.Error())

		if strings.Contains(msg, "fts5") || strings.Contains(msg, "syntax error") {
			t.Fatalf("FTS5 error for input %q (prepared=%q): %v", input, prepared, err)
		}
	})
}
