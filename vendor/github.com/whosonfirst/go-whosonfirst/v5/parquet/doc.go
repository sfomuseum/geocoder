// Package parquet converts Who's On First GeoJSON features to Parquet rows,
// writes those rows, and finds records by ID in Parquet files.
//
// It also registers the "parquet" distribution.Distribution, which writes a Parquet file for each source and for
// each placetype, to a bucket provided by the caller. See NewParquetDistribution for its URI and query parameters.
package parquet
