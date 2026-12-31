package sql

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// BOUNDS_TABLE_NAME is the default SQLite table name for bounds.
const BOUNDS_TABLE_NAME string = "bounds"

// BoundsTableOptions configures the bounds SQL table.
type BoundsTableOptions struct{}

// DefaultBoundsTableOptions returns the default options for the bounds table.
func DefaultBoundsTableOptions() (*BoundsTableOptions, error) {

	opts := BoundsTableOptions{}
	return &opts, nil
}

// BoundsTable implements sfom_sql.Table for the bounds table.
type BoundsTable struct {
	sfom_sql.Table
	name    string
	options *BoundsTableOptions
}

// NewBoundsTable returns a new BoundsTable with default options.
func NewBoundsTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultBoundsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewBoundsTableWithOptions(ctx, opts)
}

// NewBoundsTableWithOptions returns a new BoundsTable configured with opts.
func NewBoundsTableWithOptions(ctx context.Context, opts *BoundsTableOptions) (sfom_sql.Table, error) {

	t := BoundsTable{
		name:    BOUNDS_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewBoundsTableWithDatabase creates and initializes the bounds table using default options.
func NewBoundsTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultBoundsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewBoundsTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewBoundsTableWithDatabaseAndOptions creates and initializes the bounds table with opts.
func NewBoundsTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *BoundsTableOptions) (sfom_sql.Table, error) {

	t, err := NewBoundsTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// Name returns the name of the bounds table.
func (t *BoundsTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the bounds table.
func (t *BoundsTable) Schema(db *db_sql.DB) (string, error) {
	return sfom_sql.LoadSchema(db, FS, BOUNDS_TABLE_NAME)
}

// InitializeTable creates the bounds table if it does not already exist.
func (t *BoundsTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// IndexRecord is not supported directly on BoundsTable.
func (t *BoundsTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
