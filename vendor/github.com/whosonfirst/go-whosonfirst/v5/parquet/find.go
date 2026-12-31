package parquet

import (
	"fmt"

	sfom_parquet "github.com/sfomuseum/go-parquet"
	wof_uri "github.com/whosonfirst/go-whosonfirst/v5/uri"
)

// FindRecord returns the Record with the Who's On First ID 'id' in the Parquet data at 'uri', or an error
// if it can't be found or read. By default this is the principal record for 'id'; pass 'args' to find one
// of its alternate geometries.
func FindRecord(uri string, id int64, args ...*wof_uri.URIArgs) (*Record, error) {

	fname, err := wof_uri.Id2Fname(id, args...)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive filename for %d, %w", id, err)
	}

	records, err := sfom_parquet.FindRecordByIdAll[*Record, int64](uri, id)

	if err != nil {
		return nil, err
	}

	var match *Record

	for _, rec := range records {

		if rec.URI != fname {
			continue
		}

		if match != nil {
			return nil, fmt.Errorf("Multiple results")
		}

		match = rec
	}

	if match == nil {
		return nil, fmt.Errorf("Not found")
	}

	return match, nil
}
