package whosonfirst

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"testing"
)

func TestNewRecord(t *testing.T) {

	ctx := context.Background()

	body, err := os.ReadFile("../fixtures/sf.geojson")

	if err != nil {
		t.Fatalf("Failed to read data, %v", err)
	}

	opts := &NewCoarseGeocoderRecordOptions{
		Body: body,
	}

	r, err := NewCoarseGeocoderRecord(ctx, opts)

	if err != nil {
		t.Fatalf("Failed to create new record, %v", err)
	}

	enc := json.NewEncoder(io.Discard)
	err = enc.Encode(r)

	if err != nil {
		t.Fatalf("Failed to encode record, %v", err)
	}
}

func TestNameAndLabelTokens(t *testing.T) {
	for _, tc := range []struct {
		names string
		want  map[string]map[string][]string
	}{
		{
			`"wof:name":"Zeitgeist USA"`,
			map[string]map[string][]string{"eng": {"preferred": {"usa", "zeitgeist"}}},
		},
		{
			`"wof:name":"Zeitgeist USA","name:eng_x_preferred":["Zeitgeist Bar"],"wof:label":"Café USA"`,
			map[string]map[string][]string{
				"eng": {"preferred": {"bar", "usa", "zeitgeist"}},
				"und": {"label": {"café", "usa"}},
			},
		},
		{
			`"wof:name":"Montréal","wof:label":"Montreal, QC"`,
			map[string]map[string][]string{
				"und": {"preferred": {"montréal"}},
				"eng": {"label": {"montreal", "qc"}},
			},
		},
		{
			`"wof:name":"O’Brien","wof:label":"  "`,
			map[string]map[string][]string{"und": {"preferred": {"o'brien"}}},
		},
	} {
		body := []byte(`{
			"type":"Feature","id":1,
			"geometry":{"type":"Point","coordinates":[-122.42,37.77]},
			"properties":{
				` + tc.names + `,
				"wof:id":1,"wof:parent_id":-1,"wof:placetype":"venue",
				"wof:country":"US","mz:is_current":1,
				"geom:latitude":37.77,"geom:longitude":-122.42
			}
		}`)
		r, err := NewCoarseGeocoderRecord(t.Context(), &NewCoarseGeocoderRecordOptions{Body: body})
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(r.Tokens, tc.want) {
			t.Errorf("names %q: got tokens %v, want %v", tc.names, r.Tokens, tc.want)
		}
	}
}

func TestRecordHash(t *testing.T) {

	ctx := context.Background()

	body, err := os.ReadFile("../fixtures/sf.geojson")

	if err != nil {
		t.Fatalf("Failed to read data, %v", err)
	}

	opts := &NewCoarseGeocoderRecordOptions{
		Body: body,
	}

	r, err := NewCoarseGeocoderRecord(ctx, opts)

	if err != nil {
		t.Fatalf("Failed to create new record, %v", err)
	}

	h1, err := r.Hash()

	if err != nil {
		t.Fatalf("Failed to hash record, %v", err)
	}

	h2, err := r.Hash()

	if err != nil {
		t.Fatalf("Failed to hash record (2), %v", err)
	}

	if h1 != h2 {
		t.Fatalf("Record hashes not match")
	}
}
