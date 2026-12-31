package coarse

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/aaronland/go-pagination"
	"github.com/aaronland/go-pagination/countable"
	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
	geocoder_sql "github.com/sfomuseum/geocoder/coarse/sql"
	"github.com/sfomuseum/geocoder/placeholder"
)

const (
	max_query_bytes = 512
	max_query_terms = 32
)

// Query executes a full-text or vector similarity query against the SQLite database and returns hydrated GeoJSON features.
func (g *SQLGeocoder) Query(ctx context.Context, req *QueryRequest, pg_opts pagination.Options) ([]*geojson.Feature, pagination.Results, error) {

	logger := slog.Default()
	t1 := time.Now()

	defer func() {
		logger.Debug("Time to query", "time", time.Since(t1))
	}()

	args := make([]any, 0)
	sb := strings.Builder{}

	count_expr := "COUNT(*) OVER() as total_count"

	if req.OmitTotalCount {
		count_expr = "0 as total_count"
	}

	var query_str string

	if len(req.QueryEmbeddings) == 0 {

		trimmed := strings.TrimSpace(req.Query)

		if len(trimmed) > max_query_bytes {
			return nil, nil, fmt.Errorf("Query exceeds maximum length of %d bytes", max_query_bytes)
		}

		if utf8.RuneCountInString(trimmed) < g.min_query_length {
			return nil, nil, fmt.Errorf("Query below min query length")
		}

		query_str = g.prepareQuery(trimmed)

		if query_str == "" {
			return nil, nil, fmt.Errorf("empty or invalid search term")
		}

		logger = logger.With("query", query_str)

		sb.WriteString(fmt.Sprintf("SELECT MIN(f.rank), %s, r.id, r.parent_id, r.name, r.placetype, r.country, r.is_current, r.latitude, r.longitude, r.inception, r.cessation, r.hierarchies", count_expr))
		sb.WriteString(" FROM tokens_fts f JOIN tokens t ON t.row_id = f.rowid JOIN records r ON r.id = t.record_id")

	} else {

		logger = logger.With("query embeddings", true)
		enc_e, err := geocoder_sql.SerializeFloat32(req.QueryEmbeddings)

		if err != nil {
			return nil, nil, fmt.Errorf("Failed to serialize embeddings, %w", err)
		}

		sb.WriteString("WITH vector_matches AS (SELECT rowid, distance FROM embeddings WHERE embedding MATCH ? AND k = ?)")
		sb.WriteString(fmt.Sprintf(" SELECT MIN(vm.distance) AS distance, %s, r.id, r.parent_id, r.name, r.placetype, r.country, r.is_current, r.latitude, r.longitude, r.inception, r.cessation, r.hierarchies", count_expr))
		sb.WriteString(" FROM vector_matches vm JOIN embeddings_records er ON er.id = vm.rowid JOIN records r ON r.id = er.record_id")

		args = append(args, enc_e)
		args = append(args, g.vector_query_k)

	}

	if req.Source != "" {
		sb.WriteString(" LEFT JOIN identifiers ir ON ir.id = r.id")
	}

	if req.DateStarts != nil || req.DateEnds != nil {
		sb.WriteString(" JOIN dates d ON r.id = d.record_id")
	}

	// Build up filters in an array rather than using sb.WriteString
	// to make it easier to reason about conditionals (AND vs. WHERE)

	filters := make([]string, 0)

	if len(req.QueryEmbeddings) == 0 {
		sb.WriteString(" WHERE f.token MATCH ?")
		args = []any{query_str}
	}

	if req.DateStarts != nil {
		filters = append(filters, "(? <= d.start_outer AND ? <= d.start_inner)")
		args = append(args, req.DateStarts.Outer.Start, req.DateStarts.Inner.Start)
	}

	if req.DateEnds != nil {
		filters = append(filters, "(d.end_inner <= ? AND d.end_outer <= ?)")
		args = append(args, req.DateEnds.Inner.End, req.DateEnds.Outer.End)
	}

	if req.Bounds != nil {

		coords := []any{
			req.Bounds.Min.X(), req.Bounds.Max.X(),
			req.Bounds.Min.Y(), req.Bounds.Max.Y(),
		}

		filters = append(filters, "EXISTS (SELECT 1 FROM bounds b WHERE b.record_id = r.id AND b.maxx >= ? AND b.minx <= ? AND b.maxy >= ? AND b.miny <= ?)")
		args = append(args, coords...)
	}

	if len(req.Placetype) > 0 {

		str_placeholders := sqlPlaceholders(len(req.Placetype))

		for _, pt := range req.Placetype {
			args = append(args, pt)
		}

		// Duplicate elements for the second IN clause array

		for _, pt := range req.Placetype {
			args = append(args, pt)
		}

		filters = append(filters, fmt.Sprintf("(r.placetype IN (%s) OR EXISTS (SELECT 1 FROM placetypes_alt p WHERE p.record_id = r.id AND p.placetype IN (%s)))", str_placeholders, str_placeholders))
	}

	if len(req.BelongsTo) > 0 {

		str_placeholders := sqlPlaceholders(len(req.BelongsTo))

		for _, anc_id := range req.BelongsTo {
			args = append(args, anc_id)
		}

		for _, anc_id := range req.BelongsTo {
			args = append(args, anc_id)
		}

		filters = append(filters, fmt.Sprintf("EXISTS (SELECT 1 FROM ancestors a LEFT JOIN identifiers ia ON a.ancestor_id = ia.id WHERE a.record_id = r.id AND (a.ancestor_id IN (%s) OR ia.identifier IN (%s)))", str_placeholders, str_placeholders))
	}

	if req.Lang != "" {
		if len(req.QueryEmbeddings) == 0 {
			filters = append(filters, "t.lang = ?")
		} else {
			filters = append(filters, "er.language = ?")
		}
		args = append(args, req.Lang)
	}

	if req.Tag != "" {
		if len(req.QueryEmbeddings) == 0 {
			filters = append(filters, "t.tag = ?")
		} else {
			filters = append(filters, "er.tag = ?")
		}
		args = append(args, req.Tag)
	}

	if len(req.Country) > 0 {

		placeholders := make([]string, len(req.Country))

		for i, pt := range req.Country {
			placeholders[i] = "?"
			args = append(args, pt)
		}

		filters = append(filters, fmt.Sprintf("r.country IN (%s)", strings.Join(placeholders, ",")))
	}

	if req.IsCurrent != nil {
		filters = append(filters, "r.is_current = ?")
		args = append(args, req.IsCurrent.StringFlag())
	}

	if req.Source != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(req.Source)
		filters = append(filters, `ir.identifier LIKE ? ESCAPE '\'`)
		args = append(args, escaped+"%")
	}

	if len(filters) > 0 {

		if len(req.QueryEmbeddings) == 0 {
			sb.WriteString(fmt.Sprintf(" AND %s", strings.Join(filters, " AND ")))
		} else {
			sb.WriteString(fmt.Sprintf(" WHERE %s", strings.Join(filters, " AND ")))
		}
	}

	sb.WriteString(" GROUP BY r.id")

	sb.WriteString(` ORDER BY (
			CASE r.is_current
				WHEN 1 THEN 0.0
				WHEN -1 THEN 1.0
				ELSE 2.0
                        END
		) ASC`)

	if len(req.QueryEmbeddings) > 0 {
		sb.WriteString(`, MIN(vm.distance) ASC`)
	} else {

		sb.WriteString(`, MIN(f.rank) ASC, MIN(CASE t.tag
					WHEN 'concordances' THEN 0.5
					WHEN 'preferred'    THEN 1.0
					WHEN 'official'    THEN 1.5
					WHEN 'variant'    THEN 2.0
					WHEN 'colloquial' THEN 2.5
					WHEN 'historical'    THEN 5.0
					WHEN 'unknown'   THEN 6.0
					ELSE 10.0
				END) ASC`)

	}

	sb.WriteString(` ,r.population_rank DESC,
			(CASE r.placetype
				WHEN 'microhood' THEN 1.0
				WHEN 'neighbourhood' THEN 1.0
				WHEN 'borough' THEN 1.5
				WHEN 'locality' THEN 2.0
				WHEN 'localadmin' THEN 2.25
				WHEN 'campus' THEN 2.5
				WHEN 'postalcode' THEN 2.9
				WHEN 'county' THEN 3.0
				WHEN 'marinearea' THEN 3.5
				WHEN 'region' THEN 4.0
				WHEN 'macroregion' THEN 4.5
				WHEN 'dependency' THEN 4.5
				WHEN 'country' THEN 5.0
				WHEN 'empire' THEN 9.0	
				ELSE 10.0
                        END) ASC`)

	page := countable.PageFromOptions(pg_opts)
	per_page := pg_opts.PerPage()

	if per_page <= 0 {
		return nil, nil, fmt.Errorf("Invalid per-page value: must be >= 1")
	}

	sb.WriteString(fmt.Sprintf(" LIMIT %d", per_page))

	if page > 1 {
		if page-1 > math.MaxInt64/per_page {
			return nil, nil, fmt.Errorf("Invalid page number: offset overflow")
		}

		offset := (page - 1) * per_page
		sb.WriteString(fmt.Sprintf(" OFFSET %d", offset))
	}

	q := sb.String()
	// slog.Info(q, "args", args)

	rows, err := g.db.QueryContext(ctx, q, args...)

	if err != nil {
		return nil, nil, err
	}

	defer rows.Close()

	var features []*geojson.Feature
	var total_count int64

	for rows.Next() {

		var rank float64
		var id int64
		var parent_id int64
		var name string
		var country string
		var placetype string
		var is_current int
		var latitude float64
		var longitude float64
		var inception string
		var cessation string
		var enc_hierarchies string

		err := rows.Scan(&rank, &total_count, &id, &parent_id, &name, &placetype, &country, &is_current, &latitude, &longitude, &inception, &cessation, &enc_hierarchies)

		if err != nil {
			return nil, nil, err
		}

		props := map[string]any{
			"geocoder:id":          id,
			"geocoder:parent_id":   parent_id,
			"geocoder:name":        name,
			"wof:country":          country,
			"wof:placetype":        placetype,
			"mz:is_current":        is_current,
			"edtf:inception":       inception,
			"edtf:cessation":       cessation,
			"geocoder:hierarchies": enc_hierarchies,
			"geocoder:rank":        rank,
		}

		pt := orb.Point([2]float64{longitude, latitude})
		f := geojson.NewFeature(pt)

		f.ID = id
		f.Properties = props
		features = append(features, f)
	}

	err = rows.Err()

	if err != nil {
		return nil, nil, err
	}

	logger = logger.With("total", total_count)

	g.assignExtraBatch(ctx, features)

	pg_rsp, err := countable.NewResultsFromCountWithOptions(pg_opts, total_count)

	if err != nil {
		return nil, nil, fmt.Errorf("Failed to create pagination response, %w", err)
	}

	return features, pg_rsp, nil
}

func (g *SQLGeocoder) prepareQuery(input string) string {

	if re_machinetag.MatchString(input) {
		// To do: Support wildcards
		input = strings.ReplaceAll(input, ":", "_")
		input = strings.ReplaceAll(input, "=", "__")
		input = strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-' {
				return r
			}
			return -1
		}, input)

		if input == "" {
			return ""
		}

		// Double-quote so hyphens (FTS5 NOT operator) and keywords are treated as literals.
		return `"` + input + `"`
	}

	words := strings.Fields(placeholder.Normalize(input))

	if len(words) == 0 {
		return ""
	}

	if len(words) > max_query_terms {
		words = words[:max_query_terms]
	}

	sanitized := make([]string, 0, len(words))
	rune_total := 0

	for _, word := range words {

		// Strip characters that disrupt FTS5 syntax (like raw quotes or dashes)
		// while preserving Unicode letters, digits, combining marks, and apostrophes.
		clean := strings.Map(func(r rune) rune {
			// Preserve apostrophes to match placeholder.Normalize indexing behavior.
			// (Curly apostrophes are already folded to '\'' by Normalize.)
			if r == '\'' || r == '’' {
				return r
			}

			// unicode.IsLetter handles all global alphabets (Greek, Cyrillic, CJK, Arabic, etc.).
			// unicode.IsNumber handles global digits (0-9, and non-Arabic numeral systems).
			// unicode.IsMark preserves combining marks (Arabic/Hebrew diacritics, Indic/Thai
			// vowel signs, and any accents not precomposed by NFKC).
			if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
				return r
			}

			return -1
		}, word)

		if clean != "" {
			sanitized = append(sanitized, clean)
			rune_total += utf8.RuneCountInString(clean)
		}
	}

	if len(sanitized) == 0 {
		return ""
	}

	// Enforce min_query_length on the sanitized content before quoting or appending '*'.
	if rune_total < g.min_query_length {
		return ""
	}

	// Quote every term so FTS5 keywords (AND, OR, NOT, NEAR) and apostrophes are treated as literals.
	for i, term := range sanitized {
		sanitized[i] = `"` + term + `"`
	}

	last_idx := len(sanitized) - 1
	sanitized[last_idx] = sanitized[last_idx] + "*"

	return strings.Join(sanitized, " AND ")
}
