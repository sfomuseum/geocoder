package parquet

import (
	"encoding/json/v2"
	"fmt"
	"io"

	_ "github.com/whosonfirst/go-whosonfirst/v5/geojson"
	"github.com/whosonfirst/go-whosonfirst/v5/uri"

	"github.com/paulmach/orb/encoding/wkb"
	"github.com/paulmach/orb/geojson"
)

// Record is a Parquet row for a Who's On First feature. Geometry is WKB-encoded and Properties is the JSON-encoded
// properties dictionary.
type Record struct {
	// Id is the wof:id of the feature.
	Id int64 `parquet:"id" description:"The wof:id of the feature."`
	// ParentId is the wof:parent_id of the feature.
	ParentId int64 `parquet:"parent_id" description:"The wof:parent_id of the feature."`
	// Placetype is the wof:placetype of the feature.
	Placetype string `parquet:"placetype,dict,zstd" description:"The wof:placetype of the feature. An alternate geometry in a placetype file has the placetype of its record."`
	// Country is the wof:country of the feature.
	Country string `parquet:"country,dict,zstd" description:"The wof:country of the feature."`
	// Geometry is the WKB-encoded geometry of the feature.
	Geometry []byte `parquet:"geometry,geometry,zstd" description:"The geometry of the feature, encoded as WKB."`
	// Properties is the JSON-encoded properties dictionary of the feature.
	Properties []byte `parquet:"properties,json,zstd" description:"The properties of the feature, encoded as JSON."`
	// URI is the Who's On First filename of the feature, for example "123.geojson" or, for an alternate
	// geometry, "123-alt-{label}.geojson". Unlike Id it distinguishes a record from its alternate geometries.
	// It is empty when reading files written before this column was added. It needs to remain the last field
	// since FindRecord matches columns by position.
	URI string `parquet:"uri,zstd" description:"The filename of the feature: {id}.geojson or, for an alternate geometry, {id}-alt-{label}.geojson."`
}

// AsGeoJSON returns the record as a GeoJSON feature built from its geometry and properties.
// It returns an error if either can't be unmarshaled.
func (r *Record) AsGeoJSON() (*geojson.Feature, error) {

	geom, err := wkb.Unmarshal(r.Geometry)

	if err != nil {
		return nil, fmt.Errorf("Failed to unmarshal geometry, %w", err)
	}

	var props map[string]any

	err = json.Unmarshal(r.Properties, &props)

	if err != nil {
		return nil, fmt.Errorf("Failed to unmarshal properties, %w", err)
	}

	f := geojson.NewFeature(geom)
	f.Properties = props

	return f, nil
}

// AsGeoJSONBytes returns the JSON-encoded GeoJSON feature for the record (see AsGeoJSON).
func (r *Record) AsGeoJSONBytes() ([]byte, error) {

	f, err := r.AsGeoJSON()

	if err != nil {
		return nil, err
	}

	return json.Marshal(f, json.Deterministic(true))
}

// RecordFromGeoJSONReader reads all of 'r' and returns a Record for the GeoJSON feature it contains (see RecordFromGeoJSONBytes).
func RecordFromGeoJSONReader(r io.Reader) (*Record, error) {

	body, err := io.ReadAll(r)

	if err != nil {
		return nil, err
	}

	return RecordFromGeoJSONBytes(body)
}

// RecordFromGeoJSONBytes unmarshals 'body' as a GeoJSON feature and returns a Record for it (see RecordFromGeoJSONFeature).
func RecordFromGeoJSONBytes(body []byte) (*Record, error) {

	f, err := geojson.UnmarshalFeature(body)

	if err != nil {
		return nil, fmt.Errorf("Failed to unmarshal feature, %w", err)
	}

	return RecordFromGeoJSONFeature(f)
}

// RecordFromGeoJSONFeature returns a Record for 'f'. The geometry is WKB-encoded and the properties JSON-encoded.
// The URI is derived from "wof:id" and, for alternate geometries, "src:alt_label".
// It returns an error if the geometry can't be marshaled, "wof:id" is missing, or any of these properties has a
// value of an unexpected type. A missing "wof:parent_id" becomes -1, a missing "wof:placetype" becomes "custom" and
// a missing "wof:country" becomes "XX".
func RecordFromGeoJSONFeature(f *geojson.Feature) (*Record, error) {

	geom, err := wkb.Marshal(f.Geometry, wkb.DefaultByteOrder)

	if err != nil {
		return nil, fmt.Errorf("Failed to marshal geometry, %w", err)
	}

	id, err := propertyInt64(f.Properties, "wof:id", -1, true)

	if err != nil {
		return nil, err
	}

	pid, err := propertyInt64(f.Properties, "wof:parent_id", -1, false)

	if err != nil {
		return nil, err
	}

	pt, err := propertyString(f.Properties, "wof:placetype", "custom")

	if err != nil {
		return nil, err
	}

	co, err := propertyString(f.Properties, "wof:country", "XX")

	if err != nil {
		return nil, err
	}

	uri_args := uri.NewDefaultURIArgs()
	alt_label, err := propertyString(f.Properties, "src:alt_label", "")

	if err != nil {
		return nil, err
	}

	if alt_label != "" {

		uri_args, err = uri.NewAlternateURIArgsFromAltLabel(alt_label)

		if err != nil {
			return nil, fmt.Errorf("Failed to parse alt label, %w", err)
		}
	}

	fname, err := uri.Id2Fname(id, uri_args)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive URI for %d, %w", id, err)
	}

	props, err := json.Marshal(f.Properties, json.Deterministic(true))

	if err != nil {
		return nil, fmt.Errorf("Failed to marshal properties for %d, %w", id, err)
	}

	record := &Record{
		Id:         id,
		URI:        fname,
		ParentId:   pid,
		Placetype:  pt,
		Country:    co,
		Geometry:   geom,
		Properties: props,
	}

	return record, nil
}

// propertyInt64 returns the numeric value of 'key' in 'props' as an int64 without panicking.
func propertyInt64(props geojson.Properties, key string, fallback int64, required bool) (int64, error) {

	val, exists := props[key]

	if !exists || val == nil {

		if required {
			return 0, fmt.Errorf("Failed to determine %s", key)
		}

		return fallback, nil
	}

	switch v := val.(type) {
	case float64:
		return int64(v), nil
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	default:
		return 0, fmt.Errorf("Expected numeric value for %s, got %T (%v)", key, val, val)
	}
}

// propertyString returns the string value of 'key' in 'props' without panicking.
func propertyString(props geojson.Properties, key string, fallback string) (string, error) {

	val, exists := props[key]

	if !exists || val == nil {
		return fallback, nil
	}

	str_val, ok := val.(string)

	if !ok {
		return "", fmt.Errorf("Expected string value for %s, got %T (%v)", key, val, val)
	}

	return str_val, nil
}

/*

memory D SELECT id, parent_id, placetype, properties."wof:name" AS name, ST_Centroid(geometry) FROM read_parquet('test.parquet') WHERE properties->>'$.sfomuseum:placetype'='airport' AND country = 'CA' LIMIT 5;
┌───────────┬────────────┬───────────┬────────────────────────────────────┬─────────────────────────────────────┐
│    id     │ parent_id  │ placetype │                name                │        st_centroid(geometry)        │
│   int64   │   int64    │  varchar  │                json                │        geometry('ogc:crs84')        │
├───────────┼────────────┼───────────┼────────────────────────────────────┼─────────────────────────────────────┤
│ 102554351 │  101736475 │ campus    │ "Montreal-Pierre Elliott Trudeau I │ POINT (-73.7436343824761 45.4673683 │
│           │            │           │ nternational Airport"              │ 15411896)                           │
├───────────┼────────────┼───────────┼────────────────────────────────────┼─────────────────────────────────────┤
│ 102554473 │         -1 │ campus    │ "Edmonton International Airport"   │ POINT (-113.58489936246232 53.30860 │
│           │            │           │                                    │ 794988534)                          │
├───────────┼────────────┼───────────┼────────────────────────────────────┼─────────────────────────────────────┤
│ 102554519 │   85682123 │ campus    │ "Goose Bay Airport"                │ POINT (-60.425833 53.319167)        │
├───────────┼────────────┼───────────┼────────────────────────────────────┼─────────────────────────────────────┤
│ 102554947 │ 1108964229 │ campus    │ "Calgary International Airport"    │ POINT (-114.00691541254936 51.12049 │
│           │            │           │                                    │ 9437034056)                         │
├───────────┼────────────┼───────────┼────────────────────────────────────┼─────────────────────────────────────┤
│ 102555091 │ 1108905413 │ campus    │ "Toronto Lester B Pearson Internat │ POINT (-79.63120282896976 43.676962 │
│           │            │           │ ional Airport"                     │ 210845375)                          │
└───────────┴────────────┴───────────┴────────────────────────────────────┴─────────────────────────────────────┘

*/
