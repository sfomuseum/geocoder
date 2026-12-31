package sql

import (
	"context"
	db_sql "database/sql"

	sfom_sql "github.com/sfomuseum/go-database/sql"
)

// TOKENS_TABLE_NAME is the default SQLite table name for tokens.
const TOKENS_TABLE_NAME string = "tokens"

// TokensTableOptions configures the tokens SQL table.
type TokensTableOptions struct{}

// DefaultTokensTableOptions returns the default options for the tokens table.
func DefaultTokensTableOptions() (*TokensTableOptions, error) {

	opts := TokensTableOptions{}

	return &opts, nil
}

// TokensTable implements sfom_sql.Table for the tokens table.
type TokensTable struct {
	sfom_sql.Table
	name    string
	options *TokensTableOptions
}

// NewTokensTable returns a new TokensTable with default options.
func NewTokensTable(ctx context.Context) (sfom_sql.Table, error) {

	opts, err := DefaultTokensTableOptions()

	if err != nil {
		return nil, err
	}

	return NewTokensTableWithOptions(ctx, opts)
}

// NewTokensTableWithOptions returns a new TokensTable configured with opts.
func NewTokensTableWithOptions(ctx context.Context, opts *TokensTableOptions) (sfom_sql.Table, error) {

	t := TokensTable{
		name:    TOKENS_TABLE_NAME,
		options: opts,
	}

	return &t, nil
}

// NewTokensTableWithDatabase creates and initializes the tokens table using default options.
func NewTokensTableWithDatabase(ctx context.Context, db *db_sql.DB) (sfom_sql.Table, error) {

	opts, err := DefaultTokensTableOptions()

	if err != nil {
		return nil, err
	}

	return NewTokensTableWithDatabaseAndOptions(ctx, db, opts)
}

// NewTokensTableWithDatabaseAndOptions creates and initializes the tokens table with opts.
func NewTokensTableWithDatabaseAndOptions(ctx context.Context, db *db_sql.DB, opts *TokensTableOptions) (sfom_sql.Table, error) {

	t, err := NewTokensTableWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	err = t.InitializeTable(ctx, db)

	if err != nil {
		return nil, err
	}

	return t, nil
}

// InitializeTable creates the tokens table if it does not already exist.
func (t *TokensTable) InitializeTable(ctx context.Context, db *db_sql.DB) error {
	return sfom_sql.CreateTableIfNecessary(ctx, db, t)
}

// Name returns the name of the tokens table.
func (t *TokensTable) Name() string {
	return t.name
}

// Schema renders the DDL schema for the tokens table.
func (t *TokensTable) Schema(db *db_sql.DB) (string, error) {
	return sfom_sql.LoadSchema(db, FS, TOKENS_TABLE_NAME)
}

// IndexRecord is not supported directly on TokensTable.
func (t *TokensTable) IndexRecord(ctx context.Context, db *db_sql.DB, tx *db_sql.Tx, i any) error {
	return NotSupportedError
}
