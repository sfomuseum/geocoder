package sql

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// IDENTIFIERS_TABLE_NAME is the default SQLite table name for identifiers.
const IDENTIFIERS_TABLE_NAME string = "identifiers"

// IdentifiersTableOptions configures the identifiers SQL table.
type IdentifiersTableOptions struct{}

// DefaultIdentifiersTableOptions returns the default options for the identifiers table.
func DefaultIdentifiersTableOptions() (*IdentifiersTableOptions, error) {

	opts := IdentifiersTableOptions{}

	return &opts, nil
}

// IdentifiersTable implements sfom_sql.Table for the identifiers table.
type IdentifiersTable struct {
	sfom_sql.Table
	name    string
	options *IdentifiersTableOptions
}

// NewIdentifiersTable returns a new IdentifiersTable with default options.
func NewIdentifiersTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultIdentifiersTableOptions()

	if err != nil {
		return nil, err
	}

	return NewIdentifiersTableWithOptions(ctx, opts)
}

// NewIdentifiersTableWithOptions returns a new IdentifiersTable configured with opts.
func NewIdentifiersTableWithOptions(ctx context.Context, opts *IdentifiersTableOptions) (sfom_sql.Table, error) {

	t := IdentifiersTable{
		name:    IDENTIFIERS_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewIdentifiersTableWithDatabase creates and initializes the identifiers table using default options.
func NewIdentifiersTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultIdentifiersTableOptions()

	if err != nil {
		return nil, err
	}

	return NewIdentifiersTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewIdentifiersTableWithDatabaseAndOptions creates and initializes the identifiers table with opts.
func NewIdentifiersTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *IdentifiersTableOptions) (sfom_sql.Table, error) {

	t, err := NewIdentifiersTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// InitializeTable creates the identifiers table if it does not already exist.
func (t *IdentifiersTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// Name returns the name of the identifiers table.
func (t *IdentifiersTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the identifiers table.
func (t *IdentifiersTable) Schema(db *db_sql.DB) (string, error) {
	return sfom_sql.LoadSchema(db, FS, IDENTIFIERS_TABLE_NAME)
}

// IndexRecord is not supported directly on IdentifiersTable.
func (t *IdentifiersTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
