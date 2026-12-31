package coarse

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/aaronland/go-pagination/countable"
	"github.com/paulmach/orb"
	"github.com/sfomuseum/geocoder/x/vec"
	"github.com/sfomuseum/go-edtf/unix"
	"github.com/whosonfirst/go-whosonfirst/v5/flags/existential"
)

func testCreateDatabase(ctx context.Context, to_index ...string) (Geocoder, error) {

	db, err := NewSQLGeocoder(ctx, "sql://sqlite?dsn=:memory:")

	if err != nil {
		return nil, err
	}

	err = db.PreIndex(ctx)

	if err != nil {
		return nil, err
	}

	for _, path := range to_index {

		body, err := os.ReadFile(path)

		if err != nil {
			return nil, err
		}

		var rec *Record

		err = json.Unmarshal(body, &rec)

		if err != nil {
			return nil, err
		}

		err = db.AddRecord(ctx, rec)

		if err != nil {
			return nil, err
		}
	}

	err = db.PostIndex(ctx)

	if err != nil {
		return nil, err
	}

	return db, nil
}

func TestSQLGeocoder(t *testing.T) {

	ctx := context.Background()

	db, err := testCreateDatabase(ctx)

	if err != nil {
		t.Fatalf("Failed to create SQL geocoder, %v", err)
	}

	err = db.Close()

	if err != nil {
		t.Fatalf("Failed to close database, %v", err)
	}
}

func TestSQLGeocoderIndex(t *testing.T) {

	ctx := context.Background()

	db, err := testCreateDatabase(ctx, "../fixtures/sf-coarse.json")

	if err != nil {
		t.Fatalf("Failed to create SQL geocoder, %v", err)
	}

	err = db.Close()

	if err != nil {
		t.Fatalf("Failed to close database, %v", err)
	}
}

func TestSQLGeocoderQuery(t *testing.T) {

	ctx := context.Background()

	db, err := testCreateDatabase(ctx, "../fixtures/sf-coarse.json")

	if err != nil {
		t.Fatalf("Failed to create SQL geocoder, %v", err)
	}

	pg_opts, err := countable.NewCountableOptions()

	if err != nil {
		t.Fatalf("Failed to create pagination options, %v", err)
	}

	req := &QueryRequest{
		Query: "San Francisco",
	}

	rsp, _, err := db.Query(ctx, req, pg_opts)

	if err != nil {
		t.Fatalf("Failed to query database (1), %v", err)
	}

	if len(rsp) != 1 {
		t.Fatalf("Expected count of 1 but got %d", len(rsp))
	}

	rec := rsp[0]

	rec_id := rec.Properties.MustString("geocoder:id", "")

	if rec_id != "wof:id=85922583" {
		t.Fatalf("Invalid ID: '%v'", rec_id)
	}

	req2 := &QueryRequest{
		Query: "San Francisco",
		Placetype: []string{
			"region",
		},
	}

	rsp2, _, err := db.Query(ctx, req2, pg_opts)

	if err != nil {
		t.Fatalf("Failed to query database (2), %v", err)
	}

	if len(rsp2) != 0 {
		t.Fatalf("Expected count of 0 but got %d (2)", len(rsp))
	}

	req3 := &QueryRequest{
		Query: "SF",
		BelongsTo: []string{
			"wof:id=102087579",
		},
	}

	rsp3, _, err := db.Query(ctx, req3, pg_opts)

	if err != nil {
		t.Fatalf("Failed to query database (3), %v", err)
	}

	if len(rsp3) != 1 {
		t.Fatalf("Expected count of 1 but got %d (3)", len(rsp3))
	}

	//

	is_current, err := existential.NewKnownUnknownFlag(1)

	if err != nil {
		t.Fatalf("Failed to create existential flag, %v", err)
	}

	req4 := &QueryRequest{
		Query:     "Frisco",
		IsCurrent: is_current,
	}

	rsp4, _, err := db.Query(ctx, req4, pg_opts)

	if err != nil {
		t.Fatalf("Failed to query database (4), %v", err)
	}

	if len(rsp4) != 1 {
		t.Fatalf("Expected count of 1 but got %d (4)", len(rsp4))
	}

	//

	not_current, err := existential.NewKnownUnknownFlag(0)

	if err != nil {
		t.Fatalf("Failed to create existential flag, %v", err)
	}

	req5 := &QueryRequest{
		Query:     "Frisco",
		IsCurrent: not_current,
	}

	rsp5, _, err := db.Query(ctx, req5, pg_opts)

	if err != nil {
		t.Fatalf("Failed to query database (5), %v", err)
	}

	if len(rsp5) != 0 {
		t.Fatalf("Expected count of 0 but got %d (5)", len(rsp5))
	}

	//

	req6 := &QueryRequest{
		Query: "サンフランシスコ",
	}

	rsp6, _, err := db.Query(ctx, req6, pg_opts)

	if err != nil {
		t.Fatalf("Failed to query database (6), %v", err)
	}

	if len(rsp6) != 1 {
		t.Fatalf("Expected count of 1 but got %d (6)", len(rsp))
	}

	rec6 := rsp6[0]
	rec6_id := rec6.Properties.MustString("geocoder:id", "")

	if rec6_id != "wof:id=85922583" {
		t.Fatalf("Invalid ID: '%s' (6)", rec6_id)
	}

	//

	err = db.Close()

	if err != nil {
		t.Fatalf("Failed to close database, %v", err)
	}
}

func TestSQLGeocoderFiltersAndLifecycle(t *testing.T) {

	ctx := context.Background()

	db, err := testCreateDatabase(ctx, "../fixtures/sf-coarse.json")

	if err != nil {
		t.Fatalf("Failed to create SQL geocoder, %v", err)
	}
	defer db.Close()

	pg_opts, err := countable.NewCountableOptions()

	if err != nil {
		t.Fatalf("Failed to create pagination options, %v", err)
	}

	// Country filter (previously failed with double AND)
	rsp, _, err := db.Query(ctx, &QueryRequest{
		Query:   "San Francisco",
		Country: []string{"US"},
	}, pg_opts)
	if err != nil {
		t.Fatalf("Country filter query failed, %v", err)
	}
	if len(rsp) != 1 {
		t.Fatalf("Expected 1 result for country=US, got %d", len(rsp))
	}

	// Lang/Tag filter (previously referenced non-existent r.lang / r.tag columns)
	rsp, _, err = db.Query(ctx, &QueryRequest{
		Query: "San Francisco",
		Lang:  "eng",
		Tag:   "preferred",
	}, pg_opts)
	if err != nil {
		t.Fatalf("Lang/Tag filter query failed, %v", err)
	}
	if len(rsp) != 1 {
		t.Fatalf("Expected 1 result for lang=eng tag=preferred, got %d", len(rsp))
	}

	// Source wildcard escaping (% should not match wof:id=85922583)
	rsp, _, err = db.Query(ctx, &QueryRequest{
		Query:  "San Francisco",
		Source: "%",
	}, pg_opts)
	if err != nil {
		t.Fatalf("Source filter query failed, %v", err)
	}
	if len(rsp) != 0 {
		t.Fatalf("Expected 0 results for source='%%', got %d", len(rsp))
	}

	// Lifecycle: RecordExists, HasRecordHashChanged, RemoveRecord
	exists, err := db.RecordExists(ctx, "wof:id=85922583")
	if err != nil {
		t.Fatalf("RecordExists failed, %v", err)
	}
	if !exists {
		t.Fatalf("Expected record wof:id=85922583 to exist")
	}

	body, err := os.ReadFile("../fixtures/sf-coarse.json")
	if err != nil {
		t.Fatalf("Failed to read fixture, %v", err)
	}
	var rec *Record
	if err := json.Unmarshal(body, &rec); err != nil {
		t.Fatalf("Failed to unmarshal fixture, %v", err)
	}
	exists, changed, err := db.HasRecordHashChanged(ctx, rec)
	if err != nil {
		t.Fatalf("HasRecordHashChanged failed, %v", err)
	}
	if !exists || changed {
		t.Fatalf("Expected exists=true, changed=false; got exists=%v, changed=%v", exists, changed)
	}

	if err := db.RemoveRecord(ctx, "wof:id=85922583"); err != nil {
		t.Fatalf("RemoveRecord failed, %v", err)
	}

	exists, err = db.RecordExists(ctx, "wof:id=85922583")
	if err != nil {
		t.Fatalf("RecordExists after remove failed, %v", err)
	}
	if exists {
		t.Fatalf("Expected record wof:id=85922583 to be removed")
	}
}

func TestSQLGeocoderVectorEmbeddings(t *testing.T) {

	ctx := context.Background()

	db, err := NewSQLGeocoder(ctx, "sql://sqlite?dsn=:memory:")

	if err != nil {
		t.Fatalf("Failed to create SQL geocoder, %v", err)
	}

	defer db.Close()

	err = db.PreIndex(ctx)

	if err != nil {
		t.Fatalf("PreIndex failed, %v", err)
	}

	body, err := os.ReadFile("../fixtures/sf-coarse.json")

	if err != nil {
		t.Fatalf("Failed to read fixture, %v", err)
	}

	var rec *Record
	err = json.Unmarshal(body, &rec)

	if err != nil {
		t.Fatalf("Failed to unmarshal fixture, %v", err)
	}

	embedding := make([]float32, vec.DEFAULT_EMBEDDINGS_DIMENSIONS)
	embedding[0] = 1.0

	emb_entry := &Embeddings{
		Language:   "eng",
		Tag:        "preferred",
		Embeddings: embedding,
	}

	rec.VectorEmbeddings = []*VectorEmbeddings{
		{
			Model:      "test-model",
			Embeddings: []*Embeddings{emb_entry},
		},
	}

	err = db.AddRecord(ctx, rec)

	if err != nil {
		t.Fatalf("AddRecord failed, %v", err)
	}

	other_body, err := os.ReadFile("../fixtures/nyc-coarse.json")

	if err != nil {
		t.Fatalf("Failed to read second fixture, %v", err)
	}

	var other_rec *Record
	err = json.Unmarshal(other_body, &other_rec)

	if err != nil {
		t.Fatalf("Failed to unmarshal second fixture, %v", err)
	}

	other_embedding := make([]float32, vec.DEFAULT_EMBEDDINGS_DIMENSIONS)
	other_embedding[1] = 1.0

	other_emb_entry := &Embeddings{
		Language:   "eng",
		Tag:        "preferred",
		Embeddings: other_embedding,
	}

	other_rec.VectorEmbeddings = []*VectorEmbeddings{
		{
			Model:      "test-model",
			Embeddings: []*Embeddings{other_emb_entry},
		},
	}

	err = db.AddRecord(ctx, other_rec)

	if err != nil {
		t.Fatalf("AddRecord (second) failed, %v", err)
	}

	err = db.PostIndex(ctx)

	if err != nil {
		t.Fatalf("PostIndex failed, %v", err)
	}

	pg_opts, err := countable.NewCountableOptions()

	if err != nil {
		t.Fatalf("Failed to create pagination options, %v", err)
	}

	query_req := &QueryRequest{
		QueryEmbeddings: embedding,
		Lang:            "eng",
		Tag:             "preferred",
	}

	rsp, _, err := db.Query(ctx, query_req, pg_opts)

	if err != nil {
		t.Fatalf("Vector query failed, %v", err)
	}

	if len(rsp) != 2 {
		t.Fatalf("Expected 2 vector results, got %d", len(rsp))
	}

	got_id := rsp[0].Properties.MustString("geocoder:id", "")

	if got_id != "wof:id=85922583" {
		t.Fatalf("Expected top match 'wof:id=85922583', got '%s'", got_id)
	}

	first_rank, ok := rsp[0].Properties["geocoder:rank"].(float64)

	if !ok || first_rank != 0.0 {
		t.Fatalf("Expected exact binary vector match distance 0.0, got %v", rsp[0].Properties["geocoder:rank"])
	}

	second_rank, ok := rsp[1].Properties["geocoder:rank"].(float64)

	if !ok || second_rank <= first_rank {
		t.Fatalf("Expected second match distance > %v, got %v", first_rank, rsp[1].Properties["geocoder:rank"])
	}

	err = db.RemoveRecord(ctx, "wof:id=85922583")

	if err != nil {
		t.Fatalf("RemoveRecord failed, %v", err)
	}

	rsp_after, _, err := db.Query(ctx, query_req, pg_opts)

	if err != nil {
		t.Fatalf("Vector query after remove failed, %v", err)
	}

	if len(rsp_after) != 1 {
		t.Fatalf("Expected 1 vector result after remove, got %d", len(rsp_after))
	}

	remaining_id := rsp_after[0].Properties.MustString("geocoder:id", "")

	if remaining_id != "wof:id=85977539" {
		t.Fatalf("Expected remaining match 'wof:id=85977539', got '%s'", remaining_id)
	}
}

func TestSQLGeocoderBoundsAndMachineTag(t *testing.T) {

	ctx := context.Background()

	db, err := testCreateDatabase(ctx, "../fixtures/sf-coarse.json")

	if err != nil {
		t.Fatalf("Failed to create SQL geocoder, %v", err)
	}

	defer db.Close()

	pg_opts, err := countable.NewCountableOptions()

	if err != nil {
		t.Fatalf("Failed to create pagination options, %v", err)
	}

	inside_bounds := orb.Bound{
		Min: orb.Point{-122.5, 37.7},
		Max: orb.Point{-122.3, 37.85},
	}

	inside_req := &QueryRequest{
		Query:  "San Francisco",
		Bounds: &inside_bounds,
	}

	inside_rsp, _, err := db.Query(ctx, inside_req, pg_opts)

	if err != nil {
		t.Fatalf("Inside bounds query failed, %v", err)
	}

	if len(inside_rsp) != 1 {
		t.Fatalf("Expected 1 result inside bounds, got %d", len(inside_rsp))
	}

	outside_bounds := orb.Bound{
		Min: orb.Point{-74.1, 40.6},
		Max: orb.Point{-73.8, 40.8},
	}

	outside_req := &QueryRequest{
		Query:  "San Francisco",
		Bounds: &outside_bounds,
	}

	outside_rsp, _, err := db.Query(ctx, outside_req, pg_opts)

	if err != nil {
		t.Fatalf("Outside bounds query failed, %v", err)
	}

	if len(outside_rsp) != 0 {
		t.Fatalf("Expected 0 results outside bounds, got %d", len(outside_rsp))
	}

	sql_gc := db.(*SQLGeocoder)
	sanitized := sql_gc.prepareQuery(`gn:id="123"*OR(4)`)

	if sanitized != `"gn_id__123OR4"` {
		t.Fatalf("Expected %q, got %q", `"gn_id__123OR4"`, sanitized)
	}

	apostrophe_q := sql_gc.prepareQuery("O'Brien")

	if apostrophe_q != `"O'Brien"*` {
		t.Fatalf("Expected %q, got %q", `"O'Brien"*`, apostrophe_q)
	}

	curly_q := sql_gc.prepareQuery("O’Brien")

	if curly_q != `"O'Brien"*` {
		t.Fatalf("Expected %q for curly apostrophe, got %q", `"O'Brien"*`, curly_q)
	}

	marks_q := sql_gc.prepareQuery("مُحَمَّد")

	if marks_q != `"مُحَمَّد"*` {
		t.Fatalf("Expected combining marks to be preserved, got %q", marks_q)
	}

	// Single-rune CJK query should be rejected (< min_query_length runes)
	cjk_req := &QueryRequest{
		Query: "京",
	}

	_, _, err = db.Query(ctx, cjk_req, pg_opts)

	if err == nil {
		t.Fatalf("Expected error for 1-rune query below min_query_length")
	}

	// Single letter with trailing space must also be rejected
	padded_req := &QueryRequest{
		Query: "a ",
	}

	_, _, err = db.Query(ctx, padded_req, pg_opts)

	if err == nil {
		t.Fatalf("Expected error for 1-rune query with trailing space")
	}

	// Page offset overflow must return an error instead of wrapping int64
	overflow_opts, err := countable.NewCountableOptions()

	if err != nil {
		t.Fatalf("Failed to create overflow pagination options, %v", err)
	}

	overflow_opts.PerPage(10)
	overflow_opts.Pointer(int64(1 << 62))

	_, _, err = db.Query(ctx, &QueryRequest{Query: "San Francisco"}, overflow_opts)

	if err == nil {
		t.Fatalf("Expected offset overflow error for huge page number")
	}

	t.Run("fallback label", func(t *testing.T) {
		root_rec := &Record{
			Id:        "test:id=1",
			ParentId:  "test:id=0",
			Name:      "Atlantis",
			Placetype: "country",
			Country:   "XZ",
			Centroid:  &orb.Point{0, 0},
			Bounds:    []orb.Bound{{Min: orb.Point{0, 0}, Max: orb.Point{1, 1}}},
			IsCurrent: "1",
			Tokens: map[string]map[string][]string{
				"eng": {"preferred": {"atlantis"}},
			},
		}

		err := db.AddRecord(ctx, root_rec)

		if err != nil {
			t.Fatalf("Failed to add root record, %v", err)
		}

		err = db.Flush(ctx)

		if err != nil {
			t.Fatalf("Failed to flush root record, %v", err)
		}

		rsp, _, err := db.Query(ctx, &QueryRequest{Query: "Atlantis"}, pg_opts)

		if err != nil {
			t.Fatalf("Failed to query root record, %v", err)
		}

		if len(rsp) != 1 {
			t.Fatalf("Expected 1 result, got %d", len(rsp))
		}

		got_label := rsp[0].Properties.MustString("geocoder:label", "")

		if got_label != "Atlantis" {
			t.Fatalf("Expected fallback label 'Atlantis', got '%s'", got_label)
		}
	})
}

func TestSQLGeocoderLabels(t *testing.T) {

	ctx := context.Background()

	to_index := []string{
		"../fixtures/sfo-coarse.json",
		"../fixtures/sf-coarse.json",
		"../fixtures/ca-coarse.json",
		"../fixtures/nyc-coarse.json",
		"../fixtures/ny-coarse.json",
		"../fixtures/us-coarse.json",
	}

	db, err := testCreateDatabase(ctx, to_index...)

	if err != nil {
		t.Fatalf("Failed to create SQL geocoder, %v", err)
	}

	pg_opts, err := countable.NewCountableOptions()

	if err != nil {
		t.Fatalf("Failed to create pagination options, %v", err)
	}

	// SFO label

	sfo_req := &QueryRequest{
		Query: "SFO",
	}

	sfo_rsp, _, err := db.Query(ctx, sfo_req, pg_opts)

	if err != nil {
		t.Fatalf("SFO query failed, %v", err)
	}

	if len(sfo_rsp) != 1 {
		t.Fatalf("Expected count of 1 but got %d", len(sfo_rsp))
	}

	sfo_rec := sfo_rsp[0]
	sfo_rec_id := sfo_rec.Properties.MustString("geocoder:id", "")

	if sfo_rec_id != "wof:id=102527513" {
		t.Fatalf("Invalid ID: '%s'", sfo_rec_id)
	}

	sfo_label := sfo_rec.Properties.MustString("geocoder:label", "")

	if sfo_label != "San Francisco International Airport, San Francisco, California, US" {
		t.Fatalf("Invalid label for SFO: '%s'", sfo_label)
	}

	// NYC labels

	nyc_req := &QueryRequest{
		Query: "NYC",
	}

	nyc_rsp, _, err := db.Query(ctx, nyc_req, pg_opts)

	if err != nil {
		t.Fatalf("NYC query failed, %v", err)
	}

	if len(nyc_rsp) != 1 {
		t.Fatalf("Expected count of 1 but got %d", len(nyc_rsp))
	}

	nyc_rec := nyc_rsp[0]

	nyc_id := nyc_rec.Properties.MustString("geocoder:id", "")
	nyc_label := nyc_rec.Properties.MustString("geocoder:label", "")

	if nyc_id != "wof:id=85977539" {
		t.Fatalf("Invalid ID: '%s'", nyc_id)
	}

	if nyc_label != "New York, New York, US" {
		t.Fatalf("Invalid label for NYC: '%s'", nyc_label)
	}

	// Clean up

	err = db.Close()

	if err != nil {
		t.Fatalf("Failed to close database, %v", err)
	}

}

func TestSQLGeocoderDates(t *testing.T) {

	ctx := context.Background()

	to_index := []string{
		"../fixtures/t3-coarse.json",
		"../fixtures/sf-coarse.json",
	}

	db, err := testCreateDatabase(ctx, to_index...)

	if err != nil {
		t.Fatalf("Failed to create SQL geocoder, %v", err)
	}

	//

	ok, date_starts, err := unix.DeriveRanges("2017/2018")

	if err != nil {
		t.Fatalf("Failed to parse start range, %v", err)
	}

	if !ok {
		t.Fatalf("Failed to derive start range")
	}

	ok, date_ends, err := unix.DeriveRanges("2020")

	if err != nil {
		t.Fatalf("Failed to parse end range, %v", err)
	}

	if !ok {
		t.Fatalf("Failed to derive end range")
	}

	req1 := &QueryRequest{
		Query:      "T3",
		DateStarts: date_starts,
		DateEnds:   date_ends,
	}

	pg_opts, err := countable.NewCountableOptions()

	if err != nil {
		t.Fatalf("Failed to create pagination options, %v", err)
	}

	rsp1, _, err := db.Query(ctx, req1, pg_opts)

	if err != nil {
		t.Fatalf("Failed to query database, %v (1)", err)
	}

	if len(rsp1) != 1 {
		t.Fatalf("Expected 1 result but got %d (1)", len(rsp1))
	}

	rsp1_id := rsp1[0].Properties.MustString("geocoder:id", "")

	if rsp1_id != "wof:id=1477855699" {
		t.Fatalf("Unexpected ID '%s'", rsp1_id)
	}

	//

	ok, date_starts, err = unix.DeriveRanges("2017/2018")

	if err != nil {
		t.Fatalf("Failed to parse start range, %v", err)
	}

	if !ok {
		t.Fatalf("Failed to derive start range")
	}

	ok, date_ends, err = unix.DeriveRanges("2019")

	if err != nil {
		t.Fatalf("Failed to parse end range, %v", err)
	}

	if !ok {
		t.Fatalf("Failed to derive end range")
	}

	req2 := &QueryRequest{
		Query:      "T3",
		DateStarts: date_starts,
		DateEnds:   date_ends,
	}

	rsp2, _, err := db.Query(ctx, req2, pg_opts)

	if err != nil {
		t.Fatalf("Failed to query database, %v (2)", err)
	}

	if len(rsp2) != 0 {
		t.Fatalf("Expected 0 results but got %d (2)", len(rsp2))
	}

	//

	err = db.Close()

	if err != nil {
		t.Fatalf("Failed to close database, %v", err)
	}

}
