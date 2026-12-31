package coarse

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/paulmach/orb"
	"github.com/sfomuseum/go-edtf"
	"github.com/sfomuseum/go-edtf/parser"
)

// Tokens stores a list of tokenised names that correspond to a particular language and tag.
// Tokens are used for full‑text search and concordance indexing.
type Tokens struct {
	// Language code (e.g. "en").
	Language string
	// Tag identifying the token set (e.g. "preferred").
	Tag string
	// Individual tokenised names.
	Tokens []string
}

// Embeddings holds a vector of float32 values that represent an embedding for a place name in a particular language and tag.
type Embeddings struct {
	// Language code (e.g. "en").
	Language string
	// Tag identifying the embedding set (e.g. "variant").
	Tag string
	// Embedding vectors.
	Embeddings []float32
}

// VectorEmbeddings groups embeddings produced by a single model.
// The Model field identifies the model name (e.g. "fasttext") and
// the Embeddings slice contains the embeddings for each language/tag
// combination that the model supports.
type VectorEmbeddings struct {
	// Name of the model that produced these embeddings.
	Model string
	// Embeddings for each language/tag pair.
	Embeddings []*Embeddings
}

// Record represents the data stored in the coarse geocoder database.
// The JSON tags are the same names that appear in Who's On First
// GeoJSON files.  The struct contains a subset of the full
// WOF schema – only the fields that are needed for coarse
// geocoding are retained.
type Record struct {
	// Id is the unique identifier of the place.
	Id string `json:"geocoder:id"`
	// ParentId is the unique identifier of the parent place.
	ParentId string `json:"geocoder:parent_id"`
	// Name is the primary name of the place.
	Name string `json:"geocoder:name"`
	// Country is the ISO 3166‑1 alpha‑2 country code of the place.
	Country string `json:"wof:country"`
	// Placetype is the primary Who's On First placetype of the place.
	Placetype string `json:"wof:placetype"`
	// PlacetypeAlt contains any alternative placetypes stored in
	// the Who's On First `wof:placetype_alt` property.
	PlacetypeAlt []string `json:"wof:placetype_alt"`
	// Hierarchies contains the ancestor hierarchies for the place.
	// Each hierarchy is a map of placetype to ancestor ID.
	Hierarchies []map[string]string `json:"geocoder:hierarchies"`
	// Centroid is the geographic centroid of the place.
	Centroid *orb.Point `json:"geo:centroid"`
	// Bounds is a slice of bounding boxes that enclose the place.
	Bounds []orb.Bound `json:"geo:bounds"`
	// Inception is the EDTF representation of the start date of the place.
	Inception string `json:"edtf:inception,omitempty"`
	// Cessation is the EDTF representation of the end date of the place.
	Cessation string `json:"edtf:cessation,omitempty"`
	// PopulationRank is an integer that indicates relative population size.
	PopulationRank int64 `json:"wof:population_rank,omitempty"`
	// IsCurrent indicates whether the place is current (1), not current (0)
	// or unknown (-1).
	IsCurrent string `json:"mz:is_current,omitempty"`
	// Tokens contains tokenised names and concordances indexed for full‑text search.
	Tokens map[string]map[string][]string `json:"tokens,omitempty"` // please make me something better...
	// VectorEmbeddings holds pre‑computed embeddings for the place.
	VectorEmbeddings []*VectorEmbeddings
}

// Hash returns a SHA‑256 digest of the record in JSON form.  The hash
// is used to determine whether a record has changed between indexing
// runs.
func (r *Record) Hash() (string, error) {

	enc, err := json.Marshal(r)

	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(enc)
	return fmt.Sprintf("%x", sum), nil
}

// DateRanges returns the four timestamp boundaries that are stored in a
// "dates" table.  The returned values are:
//
//   - start_outer – the outermost (earliest) start date
//   - start_inner – the inner (most precise) start date
//   - end_inner   – the inner end date
//   - end_outer   – the outermost end date
func (r *Record) DateRanges() (*edtf.Timestamp, *edtf.Timestamp, *edtf.Timestamp, *edtf.Timestamp) {

	// Note that there are also date range functions in sfomuseum/go-edtf/unix
	// but those are designed specfically to ensure a range which is not necessarily
	// what we want here.

	var start_outer *edtf.Timestamp
	var start_inner *edtf.Timestamp
	var end_inner *edtf.Timestamp
	var end_outer *edtf.Timestamp

	if r.Inception != "" {
		start_date, err := parser.ParseString(r.Inception)

		if err == nil && start_date.Start != nil {
			if start_date.Start.Lower != nil {
				start_outer = start_date.Start.Lower.Timestamp
			}

			if start_date.Start.Upper != nil {
				start_inner = start_date.Start.Upper.Timestamp
			}
		}
	}

	if r.Cessation != "" {
		end_date, err := parser.ParseString(r.Cessation)

		if err == nil && end_date.End != nil {
			if end_date.End.Lower != nil {
				end_inner = end_date.End.Lower.Timestamp
			}

			if end_date.End.Upper != nil {
				end_outer = end_date.End.Upper.Timestamp
			}
		}
	}

	return start_outer, start_inner, end_inner, end_outer
}

// DateStartOuter returns the earliest (outer lower) EDTF timestamp parsed from Inception.
func (r *Record) DateStartOuter() (*edtf.Timestamp, error) {

	d, err := parser.ParseString(r.Inception)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse inception string, %w", err)
	}

	if d.Start == nil {
		return nil, fmt.Errorf("Missing start (range)")
	}

	if d.Start.Lower == nil {
		return nil, fmt.Errorf("Missing start (lower)")
	}

	if d.Start.Lower.Timestamp == nil {
		return nil, fmt.Errorf("Missing start (lower timestamp)")
	}

	return d.Start.Lower.Timestamp, nil
}

// DateStartInner returns the latest (inner upper) EDTF timestamp parsed from Inception.
func (r *Record) DateStartInner() (*edtf.Timestamp, error) {

	d, err := parser.ParseString(r.Inception)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse inception string, %w", err)
	}

	if d.Start == nil {
		return nil, fmt.Errorf("Missing start (range)")
	}

	if d.Start.Upper == nil {
		return nil, fmt.Errorf("Missing start (lower)")
	}

	if d.Start.Upper.Timestamp == nil {
		return nil, fmt.Errorf("Missing start (lower timestamp)")
	}

	return d.Start.Upper.Timestamp, nil
}

// DateEndInner returns the earliest (inner lower) EDTF timestamp parsed from Cessation.
func (r *Record) DateEndInner() (*edtf.Timestamp, error) {

	d, err := parser.ParseString(r.Cessation)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse cessation string, %w", err)
	}

	if d.End == nil {
		return nil, fmt.Errorf("Missing end (range)")
	}

	if d.End.Lower == nil {
		return nil, fmt.Errorf("Missing end (lower)")
	}

	if d.End.Lower.Timestamp == nil {
		return nil, fmt.Errorf("Missing end (lower timestamp)")
	}

	return d.End.Lower.Timestamp, nil
}

// DateEndOuter returns the latest (outer upper) EDTF timestamp parsed from Cessation.
func (r *Record) DateEndOuter() (*edtf.Timestamp, error) {

	d, err := parser.ParseString(r.Cessation)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse cessation string, %w", err)
	}

	if d.End == nil {
		return nil, fmt.Errorf("Missing end (range)")
	}

	if d.End.Upper == nil {
		return nil, fmt.Errorf("Missing end (upper)")
	}

	if d.End.Upper.Timestamp == nil {
		return nil, fmt.Errorf("Missing end (upper timestamp)")
	}

	return d.End.Upper.Timestamp, nil
}
