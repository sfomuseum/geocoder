package sql

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// ANCESTORS_TABLE_NAME is the default SQLite table name for ancestors.
const ANCESTORS_TABLE_NAME string = "ancestors"

// AncestorsTableOptions configures the ancestors SQL table.
type AncestorsTableOptions struct{}

// DefaultAncestorsTableOptions returns the default options for the ancestors table.
func DefaultAncestorsTableOptions() (*AncestorsTableOptions, error) {

	opts := AncestorsTableOptions{}

	return &opts, nil
}

// AncestorsTable implements sfom_sql.Table for the ancestors table.
type AncestorsTable struct {
	sfom_sql.Table
	name    string
	options *AncestorsTableOptions
}

// NewAncestorsTable returns a new AncestorsTable with default options.
func NewAncestorsTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultAncestorsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewAncestorsTableWithOptions(ctx, opts)
}

// NewAncestorsTableWithOptions returns a new AncestorsTable configured with opts.
func NewAncestorsTableWithOptions(ctx context.Context, opts *AncestorsTableOptions) (sfom_sql.Table, error) {

	t := AncestorsTable{
		name:    ANCESTORS_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewAncestorsTableWithDatabase creates and initializes the ancestors table using default options.
func NewAncestorsTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultAncestorsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewAncestorsTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewAncestorsTableWithDatabaseAndOptions creates and initializes the ancestors table with opts.
func NewAncestorsTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *AncestorsTableOptions) (sfom_sql.Table, error) {

	t, err := NewAncestorsTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// InitializeTable creates the ancestors table if it does not already exist.
func (t *AncestorsTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// Name returns the name of the ancestors table.
func (t *AncestorsTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the ancestors table.
func (t *AncestorsTable) Schema(db *db_sql.DB) (string, error) {
	return sfom_sql.LoadSchema(db, FS, ANCESTORS_TABLE_NAME)
}

// IndexRecord is not supported directly on AncestorsTable.
func (t *AncestorsTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
