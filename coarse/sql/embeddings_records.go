package sql

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// EMBEDDINGS_RECORDS_TABLE_NAME is the default SQLite table name for embeddings_records.
const EMBEDDINGS_RECORDS_TABLE_NAME string = "embeddings_records"

// EmbeddingsRecordsTableOptions configures the embeddings_records SQL table.
type EmbeddingsRecordsTableOptions struct{}

// DefaultEmbeddingsRecordsTableOptions returns the default options for the embeddings_records table.
func DefaultEmbeddingsRecordsTableOptions() (*EmbeddingsRecordsTableOptions, error) {

	opts := EmbeddingsRecordsTableOptions{}

	return &opts, nil
}

// EmbeddingsRecordsTable implements sfom_sql.Table for the embeddings_records table.
type EmbeddingsRecordsTable struct {
	sfom_sql.Table
	name    string
	options *EmbeddingsRecordsTableOptions
}

// NewEmbeddingsRecordsTable returns a new EmbeddingsRecordsTable with default options.
func NewEmbeddingsRecordsTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultEmbeddingsRecordsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewEmbeddingsRecordsTableWithOptions(ctx, opts)
}

// NewEmbeddingsRecordsTableWithOptions returns a new EmbeddingsRecordsTable configured with opts.
func NewEmbeddingsRecordsTableWithOptions(ctx context.Context, opts *EmbeddingsRecordsTableOptions) (sfom_sql.Table, error) {

	t := EmbeddingsRecordsTable{
		name:    EMBEDDINGS_RECORDS_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewEmbeddingsRecordsTableWithDatabase creates and initializes the embeddings_records table using default options.
func NewEmbeddingsRecordsTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultEmbeddingsRecordsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewEmbeddingsRecordsTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewEmbeddingsRecordsTableWithDatabaseAndOptions creates and initializes the embeddings_records table with opts.
func NewEmbeddingsRecordsTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *EmbeddingsRecordsTableOptions) (sfom_sql.Table, error) {

	t, err := NewEmbeddingsRecordsTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// InitializeTable creates the embeddings_records table if it does not already exist.
func (t *EmbeddingsRecordsTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// Name returns the name of the embeddings_records table.
func (t *EmbeddingsRecordsTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the embeddings_records table.
func (t *EmbeddingsRecordsTable) Schema(db *db_sql.DB) (string, error) {
	return sfom_sql.LoadSchema(db, FS, EMBEDDINGS_RECORDS_TABLE_NAME)
}

// IndexRecord is not supported directly on EmbeddingsRecordsTable.
func (t *EmbeddingsRecordsTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
