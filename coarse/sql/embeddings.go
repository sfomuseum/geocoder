package sql

// To do: Update to handle compressions and dimensions

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// EMBEDDINGS_TABLE_NAME is the default SQLite table name for embeddings.
const EMBEDDINGS_TABLE_NAME string = "embeddings"

// EmbeddingsTableOptions configures the embeddings SQL table.
type EmbeddingsTableOptions struct {
	// Dimensions is the vector embedding dimensionality.
	Dimensions  int
	// Compression is the sqlite-vec compression mode.
	Compression string
}

// EmbeddingsTableSchemaVars holds template variables for rendering the embeddings schema.
type EmbeddingsTableSchemaVars struct {
	// Name is the SQL table name.
	Name        string
	// Dimensions is the vector embedding dimensionality.
	Dimensions  int
	// Compression is the sqlite-vec compression mode.
	Compression string
}

// DefaultEmbeddingsTableOptions returns the default options for the embeddings table.
func DefaultEmbeddingsTableOptions() (*EmbeddingsTableOptions, error) {

	opts := EmbeddingsTableOptions{
		Dimensions:  384,
		Compression: SQLiteVecDefaultCompression,
	}

	return &opts, nil
}

// EmbeddingsTable implements sfom_sql.Table for the embeddings table.
type EmbeddingsTable struct {
	sfom_sql.Table
	name    string
	options *EmbeddingsTableOptions
}

// NewEmbeddingsTable returns a new EmbeddingsTable with default options.
func NewEmbeddingsTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultEmbeddingsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewEmbeddingsTableWithOptions(ctx, opts)
}

// NewEmbeddingsTableWithOptions returns a new EmbeddingsTable configured with opts.
func NewEmbeddingsTableWithOptions(ctx context.Context, opts *EmbeddingsTableOptions) (sfom_sql.Table, error) {

	t := EmbeddingsTable{
		name:    EMBEDDINGS_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewEmbeddingsTableWithDatabase creates and initializes the embeddings table using default options.
func NewEmbeddingsTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultEmbeddingsTableOptions()

	if err != nil {
		return nil, err
	}

	return NewEmbeddingsTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewEmbeddingsTableWithDatabaseAndOptions creates and initializes the embeddings table with opts.
func NewEmbeddingsTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *EmbeddingsTableOptions) (sfom_sql.Table, error) {

	t, err := NewEmbeddingsTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// InitializeTable creates the embeddings table if it does not already exist.
func (t *EmbeddingsTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// Name returns the name of the embeddings table.
func (t *EmbeddingsTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the embeddings table.
func (t *EmbeddingsTable) Schema(db *db_sql.DB) (string, error) {

	vars := EmbeddingsTableSchemaVars{
		Name:        t.name,
		Dimensions:  t.options.Dimensions,
		Compression: t.options.Compression,
	}

	return sfom_sql.LoadSchemaWithVars(db, FS, t.name, vars)
}

// IndexRecord is not supported directly on EmbeddingsTable.
func (t *EmbeddingsTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
