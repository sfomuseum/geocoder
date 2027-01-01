package coarse

import (
	"context"
	db_sql "database/sql"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
	_ "modernc.org/sqlite/vec"

	"github.com/bwmarrin/snowflake"
	geocoder_sql "github.com/sfomuseum/geocoder/coarse/sql"
	x_vfs "github.com/sfomuseum/geocoder/x/vfs"
	"github.com/sfomuseum/go-database/sql"
	"modernc.org/sqlite/vfs"
)

// To do: Support wildcard machine tags
var re_machinetag = regexp.MustCompile(`^[A-Za-z0-9_-]+:[A-Za-z0-9_-]+=[^\s]+$`)

// IsMachineTag reports whether value has the form namespace:predicate=value.
func IsMachineTag(value string) bool {
	return re_machinetag.MatchString(value)
}

var snowflake_node *snowflake.Node

func init() {

	ctx := context.Background()
	MustRegisterGeocoder(ctx, "sql", NewSQLGeocoder)

	n, err := snowflake.NewNode(1)

	if err != nil {
		panic(err)
	}

	snowflake_node = n
}

// DEFAULT_BULK_WORKERS is the default value stored for SQLGeocoderOptions.BulkWorkers.
const DEFAULT_BULK_WORKERS int = 50

// DEFAULT_BATCH_SIZE is the number of records buffered before SQLGeocoder flushes a batch transaction.
const DEFAULT_BATCH_SIZE int = 5000

// DEFAULT_VECTOR_K is the default number of nearest-neighbor vector matches returned by SQLite-vec queries.
const DEFAULT_VECTOR_K int = 50

// DEFAULT_MIN_QUERY_LENGTH is the minimum allowed length for full-text search query strings.
const DEFAULT_MIN_QUERY_LENGTH int = 2

// SQLGeocoder implements Geocoder backed by a SQLite database with FTS5 and sqlite-vec support.
type SQLGeocoder struct {
	Geocoder
	db                   *db_sql.DB
	tables               map[string]sql.Table
	vfs                  *vfs.FS
	vector_compression   string
	vector_query_k       int
	mu                   *sync.RWMutex
	min_query_length     int
	records              []*Record
	batch_size           int
	bulk_workers         int
	identifier_cache     *sync.Map
	identifier_str_cache *sync.Map
	hash_cache           *sync.Map
	identifier_counter   int64
	identifier_mu        *sync.RWMutex
}

// NewSQLGeocoderOptions configures a SQLGeocoder constructed with an existing database connection.
type NewSQLGeocoderOptions struct {
	// Database is the open database/sql connection to use.
	Database *db_sql.DB
	// VFS optionally holds the registered SQLite VFS instance to close when the geocoder closes.
	VFS *vfs.FS
	// BulkWorkers configures the bulk worker count recorded on the geocoder.
	BulkWorkers int
}

// NewSQLGeocoder opens a SQLite database configured by uri and returns a SQLGeocoder.
func NewSQLGeocoder(ctx context.Context, uri string) (Geocoder, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	q := u.Query()

	vfs_enable := false
	var vfs_fs_handle *vfs.FS

	switch u.Host {
	case "sqlite":

		if q.Has("vfs-enable") {

			v, err := strconv.ParseBool(q.Get("vfs-enable"))

			if err != nil {
				return nil, err
			}

			vfs_enable = v
		}

		if vfs_enable {

			vfs_base := q.Get("vfs-base")

			if vfs_base == "" {
				return nil, fmt.Errorf("Missing or empty ?vfs-base paramter")
			}

			vfs_base_u, err := url.Parse(vfs_base)

			if err != nil {
				return nil, fmt.Errorf("Failed to parse ?vfs-base parameter, %w", err)
			}

			if vfs_base_u.Scheme != "http" && vfs_base_u.Scheme != "https" || vfs_base_u.Host == "" {
				return nil, fmt.Errorf("Invalid ?vfs-base scheme or host")
			}

			vfs_dbname := q.Get("vfs-dbname")

			if vfs_dbname == "" {
				return nil, fmt.Errorf("Missing or empty ?vfs-dbname paramter")
			}

			if strings.ContainsAny(vfs_dbname, "?&#") || strings.Contains(vfs_dbname, "..") {
				return nil, fmt.Errorf("Invalid ?vfs-dbname parameter")
			}

			vfs_timeout := 5

			if q.Has("vfs-timeout") {

				v, err := strconv.Atoi(q.Get("vfs-timeout"))

				if err != nil {
					return nil, fmt.Errorf("Failed to parse ?vfs-timeout= parameter, %w", err)
				}

				if v <= 0 {
					return nil, fmt.Errorf("Invalid ?vfs-timeout= value: must be >= 1")
				}

				vfs_timeout = v
			}

			vfs_fs := &x_vfs.RemoteHTTPFS{
				BaseURL: vfs_base,
				Client: &http.Client{
					Timeout: time.Duration(vfs_timeout) * time.Second,
				},
			}

			vfs_name, created_vfs, err := vfs.New(vfs_fs)

			if err != nil {
				return nil, fmt.Errorf("Failed to derive VFS name, %w", err)
			}

			vfs_fs_handle = created_vfs

			dsn := fmt.Sprintf("file:%s?vfs=%s&mode=ro", url.PathEscape(vfs_dbname), vfs_name)
			enc_dsn := url.QueryEscape(dsn)
			uri = fmt.Sprintf("sql://sqlite?dsn=%s", enc_dsn)

			slog.Info("Rewrite geocoder URI to enable VFS", "uri", uri)
		}

	default:
		// pass
	}

	db, err := sql.OpenWithURI(ctx, uri)

	if err != nil {
		if vfs_fs_handle != nil {
			vfs_fs_handle.Close()
		}

		return nil, fmt.Errorf("Failed to open database connection, %w", err)
	}

	close_on_err := true

	defer func() {
		if close_on_err {
			db.Close()

			if vfs_fs_handle != nil {
				vfs_fs_handle.Close()
			}
		}
	}()

	db.SetMaxOpenConns(1)

	driver := sql.Driver(db)

	switch driver {
	case sql.SQLITE_DRIVER:

		db_tables, err := geocoder_sql.SQLiteTables(ctx)

		if err != nil {
			return nil, fmt.Errorf("Failed to instantiate SQLite tables, %w", err)
		}

		to_create := make([]sql.Table, 0)

		for _, t := range db_tables {
			to_create = append(to_create, t)
		}

		create_tables := true
		pragmas := []string{
			"PRAGMA SYNCHRONOUS=OFF",
			"PRAGMA FOREIGN_KEYS=OFF",
			"PRAGMA PAGE_SIZE=4096",
			"PRAGMA CACHE_SIZE=-40000",
			"PRAGMA JOURNAL_MODE=MEMORY",
			"PRAGMA TEMP_STORE=MEMORY",
		}

		if vfs_enable {
			create_tables = false
			pragmas = []string{
				"PRAGMA CACHE_SIZE=-40000",
				"PRAGMA TEMP_STORE=MEMORY",
			}
		}

		db_opts := &sql.ConfigureDatabaseOptions{
			// https://github.com/pelias/placeholder/blob/master/lib/Database.js
			Pragma:                  pragmas,
			CreateTablesIfNecessary: create_tables,
			Tables:                  to_create,
		}

		err = sql.ConfigureDatabase(ctx, db, db_opts)

		if err != nil {
			return nil, fmt.Errorf("Failed to configure database, %w", err)
		}

	default:
		return nil, fmt.Errorf("Unsupported SQL driver, %s", driver)
	}

	bulk_workers := DEFAULT_BULK_WORKERS

	if q.Has("bulk-workers") {

		v, err := strconv.Atoi(q.Get("bulk-workers"))

		if err != nil {
			return nil, fmt.Errorf("Failed to parse ?bulk-workers=, %w", err)
		}

		if v < 1 {
			return nil, fmt.Errorf("Invalid ?bulk-workers= value: must be >= 1")
		}

		bulk_workers = v
	}

	opts := &NewSQLGeocoderOptions{
		Database:    db,
		VFS:         vfs_fs_handle,
		BulkWorkers: bulk_workers,
	}

	gc, err := NewSQLGeocoderWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	close_on_err = false
	return gc, nil
}

// NewSQLGeocoderWithFS opens db_name from the given fs.FS using a SQLite VFS and returns a SQLGeocoder.
func NewSQLGeocoderWithFS(ctx context.Context, db_fs fs.FS, db_name string) (Geocoder, error) {

	if db_name == "" {
		return nil, fmt.Errorf("Missing or empty database name")
	}

	if strings.ContainsAny(db_name, "?&#") || strings.Contains(db_name, "..") {
		return nil, fmt.Errorf("Invalid database name '%s'", db_name)
	}

	vfs_name, vfs_fs, err := vfs.New(db_fs)

	if err != nil {
		return nil, fmt.Errorf("Failed to create VFS, %w", err)
	}

	close_on_err := true

	defer func() {
		if close_on_err {
			vfs_fs.Close()
		}
	}()

	dsn := fmt.Sprintf("file:%s?vfs=%s", url.PathEscape(db_name), vfs_name)
	db, err := db_sql.Open("sqlite", dsn)

	if err != nil {
		return nil, fmt.Errorf("Failed to open database, %w", err)
	}

	defer func() {
		if close_on_err {
			db.Close()
		}
	}()

	db.SetMaxOpenConns(1)

	opts := &NewSQLGeocoderOptions{
		Database:    db,
		VFS:         vfs_fs,
		BulkWorkers: DEFAULT_BULK_WORKERS,
	}

	gc, err := NewSQLGeocoderWithOptions(ctx, opts)

	if err != nil {
		return nil, err
	}

	close_on_err = false
	return gc, nil
}

// NewSQLGeocoderWithOptions validates opts.Database and constructs a SQLGeocoder.
func NewSQLGeocoderWithOptions(ctx context.Context, opts *NewSQLGeocoderOptions) (Geocoder, error) {

	if opts == nil || opts.Database == nil {
		return nil, fmt.Errorf("Missing database options or connection")
	}

	err := opts.Database.PingContext(ctx)

	if err != nil {
		return nil, fmt.Errorf("Failed to ping database, %w", err)
	}

	// To do: Account for other SQL databases
	db_tables, err := geocoder_sql.SQLiteTables(ctx)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive tables, %w", err)
	}

	mu := new(sync.RWMutex)

	identifier_cache := new(sync.Map)
	identifier_str_cache := new(sync.Map)
	hash_cache := new(sync.Map)
	identifier_mu := new(sync.RWMutex)
	identifier_counter := int64(0)

	g := &SQLGeocoder{
		db:                   opts.Database,
		tables:               db_tables,
		vfs:                  opts.VFS,
		mu:                   mu,
		vector_compression:   geocoder_sql.SQLiteVecDefaultCompression,
		vector_query_k:       DEFAULT_VECTOR_K,
		min_query_length:     DEFAULT_MIN_QUERY_LENGTH,
		records:              make([]*Record, 0),
		batch_size:           DEFAULT_BATCH_SIZE,
		bulk_workers:         opts.BulkWorkers,
		identifier_cache:     identifier_cache,
		identifier_str_cache: identifier_str_cache,
		hash_cache:           hash_cache,
		identifier_counter:   identifier_counter,
		identifier_mu:        identifier_mu,
	}

	return g, nil
}

// PreIndex drops secondary indexes and FTS structures to speed up bulk indexing.
func (g *SQLGeocoder) PreIndex(ctx context.Context) error {

	driver := sql.Driver(g.db)

	switch driver {
	case sql.SQLITE_DRIVER:

		q, err := fs.ReadFile(geocoder_sql.FS, "pre_index.sqlite.schema")

		if err != nil {
			return err
		}

		_, err = g.db.ExecContext(ctx, string(q))
		return err

	default:
		return nil
	}
}

// PostIndex flushes pending records, deduplicates auxiliary tables, rebuilds indexes, and populates FTS5.
func (g *SQLGeocoder) PostIndex(ctx context.Context) error {

	driver := sql.Driver(g.db)

	switch driver {
	case sql.SQLITE_DRIVER:

		err := g.Flush(ctx)

		if err != nil {
			return err
		}

		q, err := fs.ReadFile(geocoder_sql.FS, "post_index.sqlite.schema")

		if err != nil {
			return err
		}

		_, err = g.db.ExecContext(ctx, string(q))
		return err

	default:
		return nil
	}
}

// HasRecordHashChanged reports whether rec exists in the database and whether its content hash differs.
func (g *SQLGeocoder) HasRecordHashChanged(ctx context.Context, rec *Record) (bool, bool, error) {

	compare_hash, err := rec.Hash()

	if err != nil {
		return false, false, err
	}

	record_id, err := g.retrieveInt64IdentifierDb(ctx, rec.Id)

	if err == db_sql.ErrNoRows {
		g.hash_cache.Store(rec.Id, compare_hash)
		return false, true, nil
	} else if err != nil {
		return false, false, err
	}

	q := fmt.Sprintf("SELECT record_hash FROM %s WHERE id = ?", g.tableName("records"))
	row := g.db.QueryRowContext(ctx, q, record_id)

	var record_hash string
	err = row.Scan(&record_hash)

	switch {
	case err == db_sql.ErrNoRows:
		g.hash_cache.Store(rec.Id, compare_hash)
		return false, true, nil
	case err != nil:
		return false, false, err
	default:
		if record_hash == compare_hash {
			return true, false, nil
		}

		g.hash_cache.Store(rec.Id, compare_hash)
		return true, true, nil
	}
}

// RecordExists reports whether a record with the supplied string identifier exists in the database.
func (g *SQLGeocoder) RecordExists(ctx context.Context, id string) (bool, error) {

	record_id, err := g.retrieveInt64IdentifierDb(ctx, id)

	if err == db_sql.ErrNoRows {
		return false, nil
	} else if err != nil {
		return false, err
	}

	q := fmt.Sprintf("SELECT 1 FROM %s WHERE id = ?", g.tableName("records"))
	row := g.db.QueryRowContext(ctx, q, record_id)

	var stub int
	err = row.Scan(&stub)

	switch {
	case err == db_sql.ErrNoRows:
		return false, nil
	case err != nil:
		return false, err
	default:
		return true, nil
	}
}

// AddRecord has been moved in to geocoder_sql_add.go

// RemoveRecord deletes the record identified by id and all of its dependent rows in a transaction.
func (g *SQLGeocoder) RemoveRecord(ctx context.Context, id string) error {

	logger := slog.Default()
	logger = logger.With("id", id)

	tx, err := g.db.BeginTx(ctx, &db_sql.TxOptions{
		Isolation: db_sql.LevelDefault,
		ReadOnly:  false,
	})

	if err != nil {
		return fmt.Errorf("Failed to begin transaction, %w", err)
	}

	defer func() {

		tx.Rollback()

		if err != nil && err != db_sql.ErrTxDone {
			logger.Error("Failed to rollback transaction", "error", err)
		}

	}()

	record_id, err := g.getRecordId(ctx, tx, id)

	if err != nil {
		return err
	}

	emb_del_q := fmt.Sprintf("DELETE FROM %s WHERE rowid IN (SELECT id FROM %s WHERE record_id = ?)", g.tableName("embeddings"), g.tableName("embeddings_records"))

	if _, err := tx.ExecContext(ctx, emb_del_q, record_id); err != nil {
		return fmt.Errorf("Failed to remove %s table, %w", g.tableName("embeddings"), err)
	}

	tables := []string{
		g.tableName("placetypes_alt"),
		g.tableName("dates"),
		g.tableName("bounds"),
		g.tableName("ancestors"),
		g.tableName("tokens"),
		g.tableName("embeddings_records"),
	}

	for _, t := range tables {

		q := fmt.Sprintf("DELETE FROM %s WHERE record_id = ?", t)

		_, err := tx.ExecContext(ctx, q, record_id)

		if err != nil {
			return fmt.Errorf("Failed to remove %s table, %w", t, err)
		}
	}

	rec_del_q := fmt.Sprintf("DELETE FROM %s WHERE id = ?", g.tableName("records"))

	if _, err := tx.ExecContext(ctx, rec_del_q, record_id); err != nil {
		return fmt.Errorf("Failed to remove %s table, %w", g.tableName("records"), err)
	}

	err = tx.Commit()

	if err != nil {
		return fmt.Errorf("Failed to commit transaction, %w", err)
	}

	return nil
}

// Query has been moved in geocoder_sql_query.go

// Flush writes any buffered records to the database in a single batch transaction.
func (g *SQLGeocoder) Flush(ctx context.Context) error {

	g.mu.Lock()
	defer g.mu.Unlock()

	if len(g.records) > 0 {

		err := g.addRecords(ctx, g.records...)

		if err != nil {
			return err
		}

		g.records = make([]*Record, 0)
	}

	return nil
}

// Close closes any associated VFS and the underlying database connection.
func (g *SQLGeocoder) Close() error {

	if g.vfs != nil {
		g.vfs.Close()
	}

	return g.db.Close()
}

func (g *SQLGeocoder) uidForVectorRecord(ctx context.Context, tx *db_sql.Tx, record_id int64, model string, language string, tag string) (int64, error) {

	q := fmt.Sprintf("SELECT id FROM %s WHERE record_id = ? AND model = ? AND language = ? AND tag = ?", g.tableName("embeddings_records"))

	row := tx.QueryRowContext(ctx, q, record_id, model, language, tag)

	var id int64
	err := row.Scan(&id)

	switch {
	case err == db_sql.ErrNoRows:
		new_id := snowflake_node.Generate()
		return new_id.Int64(), nil
	case err != nil:
		return 0, err
	default:
		return id, nil
	}
}

func (g *SQLGeocoder) tableName(label string) string {

	t, ok := g.tables[label]

	if !ok {
		slog.Warn("Failed to retrieve table for label", "label", label)
		return ""
	}

	return t.Name()
}

func (g *SQLGeocoder) storeIdentifier(ctx context.Context, tx *db_sql.Tx, id string, pending map[string]int64) (int64, bool, error) {

	g.identifier_mu.Lock()
	defer g.identifier_mu.Unlock()

	if pending != nil {
		pending_id, ok := pending[id]

		if ok {
			return pending_id, false, nil
		}
	}

	record_id, err := g.retrieveInt64IdentifierTx(ctx, tx, id)

	if err == nil {
		return record_id, false, nil
	}

	record_id = atomic.AddInt64(&g.identifier_counter, 1)

	q := fmt.Sprintf("INSERT INTO %s (id, identifier) VALUES (?, ?)", g.tableName("identifiers"))

	_, err = tx.ExecContext(ctx, q, record_id, id)

	if err != nil {
		return 0, false, fmt.Errorf("Failed to store identifier %s, %w", id, err)
	}

	if pending != nil {
		pending[id] = record_id
		return record_id, true, nil
	}

	g.identifier_cache.Store(id, record_id)
	g.identifier_str_cache.Store(record_id, id)
	return record_id, true, nil
}

func (g *SQLGeocoder) retrieveStringIdentifier(ctx context.Context, id int64) (string, error) {

	cached, ok := g.identifier_str_cache.Load(id)

	if ok {
		return cached.(string), nil
	}

	q := fmt.Sprintf("SELECT identifier FROM %s WHERE id = ?", g.tableName("identifiers"))
	row := g.db.QueryRowContext(ctx, q, id)

	var identifier string
	err := row.Scan(&identifier)

	if err != nil {
		return "", err
	}

	g.identifier_str_cache.Store(id, identifier)
	g.identifier_cache.Store(identifier, id)
	return identifier, nil
}

func (g *SQLGeocoder) retrieveInt64IdentifierTx(ctx context.Context, tx *db_sql.Tx, id string) (int64, error) {

	v, ok := g.identifier_cache.Load(id)

	if ok {
		return v.(int64), nil
	}

	q := fmt.Sprintf("SELECT id FROM %s WHERE identifier = ?", g.tableName("identifiers"))
	row := tx.QueryRowContext(ctx, q, id)

	var record_id int64
	err := row.Scan(&record_id)

	if err != nil {
		return 0, err
	}

	g.identifier_cache.Store(id, record_id)
	g.identifier_str_cache.Store(record_id, id)
	return record_id, nil
}

func (g *SQLGeocoder) retrieveInt64IdentifierDb(ctx context.Context, id string) (int64, error) {

	v, ok := g.identifier_cache.Load(id)

	if ok {
		return v.(int64), nil
	}

	q := fmt.Sprintf("SELECT id FROM %s WHERE identifier = ?", g.tableName("identifiers"))
	row := g.db.QueryRowContext(ctx, q, id)

	var record_id int64
	err := row.Scan(&record_id)

	if err != nil {
		return 0, err
	}

	g.identifier_cache.Store(id, record_id)
	g.identifier_str_cache.Store(record_id, id)
	return record_id, nil
}

func (g *SQLGeocoder) getRecordId(ctx context.Context, tx *db_sql.Tx, id string) (int64, error) {

	record_id, err := g.retrieveInt64IdentifierTx(ctx, tx, id)

	if err != nil {
		return 0, err
	}

	record_q := fmt.Sprintf("SELECT id FROM %s WHERE id = ?", g.tableName("records"))
	row := tx.QueryRowContext(ctx, record_q, record_id)

	var found_id int64

	err = row.Scan(&found_id)

	if err != nil {
		return 0, err
	}

	return found_id, nil
}
