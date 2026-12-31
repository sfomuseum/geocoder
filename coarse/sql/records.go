package sql

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// RECORDS_TABLE_NAME is the default SQLite table name for records.
const RECORDS_TABLE_NAME string = "records"

// RecordsTableOptions configures the records SQL table.
type RecordsTableOptions struct {
	// IndexAltFiles controls whether alternate geometry files are indexed.
	IndexAltFiles bool
}

// DefaultRecordsTableOptions returns the default options for the records table.
func DefaultRecordsTableOptions() (*RecordsTableOptions, error) {

	opts := RecordsTableOptions{
		IndexAltFiles: false,
	}

	return &opts, nil
}

// RecordsTable implements sfom_sql.Table for the records table.
type RecordsTable struct {
	sfom_sql.Table
	name    string
	options *RecordsTableOptions
}

// NewRecordsTable returns a new RecordsTable with default options.
func NewRecordsTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultRecordsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewRecordsTableWithOptions(ctx, opts)
}

// NewRecordsTableWithOptions returns a new RecordsTable configured with opts.
func NewRecordsTableWithOptions(ctx context.Context, opts *RecordsTableOptions) (sfom_sql.Table, error) {

	t := RecordsTable{
		name:    RECORDS_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewRecordsTableWithDatabase creates and initializes the records table using default options.
func NewRecordsTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultRecordsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewRecordsTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewRecordsTableWithDatabaseAndOptions creates and initializes the records table with opts.
func NewRecordsTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *RecordsTableOptions) (sfom_sql.Table, error) {

	t, err := NewRecordsTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// InitializeTable creates the records table if it does not already exist.
func (t *RecordsTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// Name returns the name of the records table.
func (t *RecordsTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the records table.
func (t *RecordsTable) Schema(db *db_sql.DB) (string, error) {
	return sfom_sql.LoadSchema(db, FS, RECORDS_TABLE_NAME)
}

// IndexRecord is not supported directly on RecordsTable.
func (t *RecordsTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
