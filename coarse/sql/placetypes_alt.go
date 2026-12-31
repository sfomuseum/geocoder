package sql

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// PLACETYPES_ALT_TABLE_NAME is the default SQLite table name for placetypes_alt.
const PLACETYPES_ALT_TABLE_NAME string = "placetypes_alt"

// PlacetypesAltTableOptions configures the placetypes_alt SQL table.
type PlacetypesAltTableOptions struct{}

// DefaultPlacetypesAltTableOptions returns the default options for the placetypes_alt table.
func DefaultPlacetypesAltTableOptions() (*PlacetypesAltTableOptions, error) {

	opts := PlacetypesAltTableOptions{}

	return &opts, nil
}

// PlacetypesAltTable implements sfom_sql.Table for the placetypes_alt table.
type PlacetypesAltTable struct {
	sfom_sql.Table
	name    string
	options *PlacetypesAltTableOptions
}

// NewPlacetypesAltTable returns a new PlacetypesAltTable with default options.
func NewPlacetypesAltTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultPlacetypesAltTableOptions()

	if err != nil {
		return nil, err
	}

	return NewPlacetypesAltTableWithOptions(ctx, opts)
}

// NewPlacetypesAltTableWithOptions returns a new PlacetypesAltTable configured with opts.
func NewPlacetypesAltTableWithOptions(ctx context.Context, opts *PlacetypesAltTableOptions) (sfom_sql.Table, error) {

	t := PlacetypesAltTable{
		name:    PLACETYPES_ALT_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewPlacetypesAltTableWithDatabase creates and initializes the placetypes_alt table using default options.
func NewPlacetypesAltTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultPlacetypesAltTableOptions()

	if err != nil {
		return nil, err
	}

	return NewPlacetypesAltTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewPlacetypesAltTableWithDatabaseAndOptions creates and initializes the placetypes_alt table with opts.
func NewPlacetypesAltTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *PlacetypesAltTableOptions) (sfom_sql.Table, error) {

	t, err := NewPlacetypesAltTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// InitializeTable creates the placetypes_alt table if it does not already exist.
func (t *PlacetypesAltTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// Name returns the name of the placetypes_alt table.
func (t *PlacetypesAltTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the placetypes_alt table.
func (t *PlacetypesAltTable) Schema(db *db_sql.DB) (string, error) {
	return sfom_sql.LoadSchema(db, FS, PLACETYPES_ALT_TABLE_NAME)
}

// IndexRecord is not supported directly on PlacetypesAltTable.
func (t *PlacetypesAltTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
