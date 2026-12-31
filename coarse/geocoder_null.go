package coarse

import (
	"context"

	"github.com/aaronland/go-pagination"
	"github.com/aaronland/go-pagination/countable"
	"github.com/paulmach/orb/geojson"
)

func init() {
	ctx := context.Background()
	MustRegisterGeocoder(ctx, "null", NewNullGeocoder)
}

// NullGeocoder is a no-op Geocoder implementation that ignores writes and returns empty query results.
type NullGeocoder struct {
	Geocoder
}

// NewNullGeocoder returns a new NullGeocoder instance.
func NewNullGeocoder(ctx context.Context, uri string) (Geocoder, error) {

	gc := &NullGeocoder{}
	return gc, nil
}

// PreIndex is a no-op for NullGeocoder.
func (gc *NullGeocoder) PreIndex(ctx context.Context) error {
	return nil
}

// PostIndex is a no-op for NullGeocoder.
func (gc *NullGeocoder) PostIndex(ctx context.Context) error {
	return nil
}

// AddRecord is a no-op for NullGeocoder.
func (gc *NullGeocoder) AddRecord(ctx context.Context, rec *Record) error {
	return nil
}

// RemoveRecord is a no-op for NullGeocoder.
func (gc *NullGeocoder) RemoveRecord(ctx context.Context, id string) error {
	return nil
}

// RecordExists always returns false for NullGeocoder.
func (gc *NullGeocoder) RecordExists(ctx context.Context, id string) (bool, error) {
	return false, nil
}

// HasRecordHashChanged always returns (false, false, nil) for NullGeocoder.
func (gc *NullGeocoder) HasRecordHashChanged(ctx context.Context, rec *Record) (bool, bool, error) {
	return false, false, nil
}

// Query always returns an empty feature slice and zero total count.
func (qc *NullGeocoder) Query(ctx context.Context, req *QueryRequest, pg_opts pagination.Options) ([]*geojson.Feature, pagination.Results, error) {

	pg_rsp, err := countable.NewResultsFromCountWithOptions(pg_opts, 0)

	if err != nil {
		return nil, nil, err
	}

	rsp := make([]*geojson.Feature, 0)
	return rsp, pg_rsp, nil
}

// Flush is a no-op for NullGeocoder.
func (gc *NullGeocoder) Flush(ctx context.Context) error {
	return nil
}

// Close is a no-op for NullGeocoder.
func (gc *NullGeocoder) Close() error {
	return nil
}
