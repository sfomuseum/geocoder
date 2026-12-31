package sql

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// DATES_TABLE_NAME is the default SQLite table name for dates.
const DATES_TABLE_NAME string = "dates"

// DatesTableOptions configures the dates SQL table.
type DatesTableOptions struct{}

// DefaultDatesTableOptions returns the default options for the dates table.
func DefaultDatesTableOptions() (*DatesTableOptions, error) {

	opts := DatesTableOptions{}

	return &opts, nil
}

// DatesTable implements sfom_sql.Table for the dates table.
type DatesTable struct {
	sfom_sql.Table
	name    string
	options *DatesTableOptions
}

// NewDatesTable returns a new DatesTable with default options.
func NewDatesTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultDatesTableOptions()

	if err != nil {
		return nil, err
	}

	return NewDatesTableWithOptions(ctx, opts)
}

// NewDatesTableWithOptions returns a new DatesTable configured with opts.
func NewDatesTableWithOptions(ctx context.Context, opts *DatesTableOptions) (sfom_sql.Table, error) {

	t := DatesTable{
		name:    DATES_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewDatesTableWithDatabase creates and initializes the dates table using default options.
func NewDatesTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultDatesTableOptions()

	if err != nil {
		return nil, err
	}

	return NewDatesTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewDatesTableWithDatabaseAndOptions creates and initializes the dates table with opts.
func NewDatesTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *DatesTableOptions) (sfom_sql.Table, error) {

	t, err := NewDatesTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// InitializeTable creates the dates table if it does not already exist.
func (t *DatesTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// Name returns the name of the dates table.
func (t *DatesTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the dates table.
func (t *DatesTable) Schema(db *db_sql.DB) (string, error) {
	return sfom_sql.LoadSchema(db, FS, DATES_TABLE_NAME)
}

// IndexRecord is not supported directly on DatesTable.
func (t *DatesTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
