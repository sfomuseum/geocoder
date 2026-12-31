package parquet

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	sfom_parquet "github.com/sfomuseum/go-parquet"
	"github.com/tidwall/gjson"
	"github.com/whosonfirst/go-whosonfirst/v5/distribution"
	"github.com/whosonfirst/go-whosonfirst/v5/feature/properties"
	wof_writer "github.com/whosonfirst/go-writer/v3"
	"gocloud.dev/blob"
)

const (
	// Bytes of record data a source file buffers before writing a row group.
	default_source_budget = 128 << 20
	// Bytes of record data all the placetype files may buffer between them.
	default_placetype_budget = 512 << 20
)

// placetype_prefix starts the name of every placetype file.
const placetype_prefix = "whosonfirst-data-"

// placetype_custom is the placetype which does not have a placetype file.
const placetype_custom = "custom"

// ParquetDistribution writes Who's On First records to one Parquet file for each source, {name}.parquet, and at the
// same time to one file for each placetype, whosonfirst-data-{placetype}.parquet, in a single bucket. A record is added to
// the placetype files for the values of both its wof:placetype and wof:placetype_alt properties, except that
// there is no file for the "custom" placetype.
//
// Given a database, an alternate geometry (a record with a src:alt_label property) which has neither property
// is added by Commit to the placetype files of the record with the same wof:id, taking its wof:placetype.
//
// A source file is created when its writer is closed and the placetype files are created by Commit. Until then
// any existing file with the same name is left as it is. A ParquetDistribution is not safe for concurrent use.
type ParquetDistribution struct {
	// bucket is where files are created. It belongs to the caller.
	bucket *blob.Bucket
	// closed is true once resources have been released.
	closed bool
	// placetypes are the open placetype files, keyed by placetype.
	placetypes map[string]*distributionFile
	// sources are the source files which have not been closed.
	sources map[*distributionFile]bool
	// names are the names of all the files which have been started.
	names map[string]bool
	// completed describes the files which have been created.
	completed []*distribution.Info
	// buffered is the number of bytes buffered by all the placetype files.
	buffered int
	// source_budget and placetype_budget limit the number of buffered bytes.
	source_budget    int
	placetype_budget int
	// err is the first error writing to a file, after which the distribution can't be committed.
	err error
	// alternates matches alternate geometries to placetypes. It is nil if there is no database.
	alternates *alternates
	// db is the database opened from a URI, which the distribution has to close.
	db *sql.DB
	// placetypes_prefix is the prefix to assign to placetype-derived Parquet files
	placetypes_prefix string
	// with_placetypes is a boolean flag signaling that placetype-derived Parquet should be created
	with_placetypes bool
}

// ParquetDistributionOptions defines options for creating a new *ParquetDistribution instance
type ParquetDistributionOptions struct {
	// Bucket is where distribution files will be written
	Bucket *blob.Bucket
	// DB is the database used to track parent and alternate geometry placetypes
	DB *sql.DB
	// Prefix is the optional prefix to assign to placetype-derived Parquet files
	Prefix string
	// NoPlacetypes is a boolean flag signaling that placetype-derived Parquet should not be created
	NoPlacetypes bool
}

// distributionFile is a single Parquet file being written.
type distributionFile struct {
	// name is the file's key in the bucket.
	name     string
	writer   *sfom_parquet.ParquetWriter[*Record]
	buffered int
	records  int64
	// out is what the Parquet data is written to.
	out *cancelWriter
	// cancel stops the file being created when the writer is closed.
	cancel context.CancelFunc
}

// cancelWriter cancels a bucket write after an error, so that a partial file isn't created. It also counts the
// bytes written.
type cancelWriter struct {
	io.WriteCloser
	cancel context.CancelFunc
	size   int64
}

func (w *cancelWriter) Write(p []byte) (int, error) {

	n, err := w.WriteCloser.Write(p)
	w.size += int64(n)

	if err != nil {
		w.cancel()
	}

	return n, err
}

// re_placetype matches the placetype values which are safe to use in a filename.
var re_placetype = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var _ distribution.Distribution = (*ParquetDistribution)(nil)

func init() {

	err := distribution.RegisterDistribution(context.Background(), "parquet", NewParquetDistribution)

	if err != nil {
		panic(err)
	}
}

// NewParquetDistribution returns a new Distribution which writes files to the bucket 'b', configured by a URI in
// the form of:
//
//	parquet://?{PARAMETERS}
//
// The URI does not say where files are written so it can not have a host or a path. The bucket is opened and
// closed by the caller, who is also responsible for importing its driver. All the parameters are optional and
// their values must be URL query escaped:
//
//   - database-engine: The sql.Open driver name of an empty SQLite database used to match alternate geometries
//     to placetypes, as described in NewParquetDistributionWithOptions. The program must import the driver.
//     It must be used with database-dsn.
//   - database-dsn: The sql.Open data source name of that database. It must be used with database-engine.
//   - placetypes-prefix: The start of the name of every placetype file, {PREFIX}{placetype}.parquet. The default
//     is "whosonfirst-data-". It can not be empty.
//   - no-placetypes: A boolean which, if true, means that only source files are created. The default is false.
//
// Any database opened from the URI is closed by Abort or Close.
func NewParquetDistribution(ctx context.Context, uri string, b *blob.Bucket) (distribution.Distribution, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse URI, %w", err)
	}

	if u.Host != "" || u.Path != "" {
		return nil, fmt.Errorf("Invalid URI, expected parquet://?{PARAMETERS} without a host or path")
	}

	q := u.Query()

	engine := q.Get("database-engine")
	dsn := q.Get("database-dsn")

	if (engine == "") != (dsn == "") {
		return nil, fmt.Errorf("The database-engine and database-dsn parameters must be used together")
	}

	opts := &ParquetDistributionOptions{
		Bucket: b,
	}

	if q.Has("placetypes-prefix") {

		p := q.Get("placetypes-prefix")

		if p == "" {
			return nil, fmt.Errorf("?placetypes-prefix can not be empty")
		}

		opts.Prefix = p
	}

	if q.Has("no-placetypes") {

		v, err := strconv.ParseBool(q.Get("no-placetypes"))

		if err != nil {
			return nil, fmt.Errorf("Failed to parse ?no-placetypes parameter, %w", err)
		}

		opts.NoPlacetypes = v
	}

	if engine != "" {

		opts.DB, err = sql.Open(engine, dsn)

		if err != nil {
			return nil, fmt.Errorf("Failed to open database, %w", err)
		}
	}

	d, err := newParquetDistribution(ctx, opts)

	if err != nil {

		if opts.DB != nil {
			opts.DB.Close()
		}

		return nil, err
	}

	d.db = opts.DB

	return d, nil
}

// NewParquetDistributionWithOptions returns a new ParquetDistribution writing to the bucket 'opts.Bucket'.
//
// 'opts.DB' is an empty SQLite database used to match alternate geometries to placetypes. It may be nil, in which
// case alternate geometries without a placetype are only written to source files. The caller is responsible for
// closing the bucket and the database, after calling Abort or Close. 'ctx' applies to the database transaction
// for as long as the ParquetDistribution is in use.
func NewParquetDistributionWithOptions(ctx context.Context, opts *ParquetDistributionOptions) (distribution.Distribution, error) {

	d, err := newParquetDistribution(ctx, opts)

	if err != nil {
		return nil, err
	}

	return d, nil
}

func newParquetDistribution(ctx context.Context, opts *ParquetDistributionOptions) (*ParquetDistribution, error) {

	if opts.Bucket == nil {
		return nil, fmt.Errorf("Missing storage bucket")
	}

	d := &ParquetDistribution{
		bucket:            opts.Bucket,
		placetypes_prefix: placetype_prefix,
		with_placetypes:   !opts.NoPlacetypes,
		placetypes:        make(map[string]*distributionFile),
		sources:           make(map[*distributionFile]bool),
		names:             make(map[string]bool),
		source_budget:     default_source_budget,
		placetype_budget:  default_placetype_budget,
	}

	if opts.Prefix != "" {
		d.placetypes_prefix = opts.Prefix
	}

	// Alternate geometries are only matched for the benefit of the placetype files
	if opts.DB != nil && d.with_placetypes {

		a, err := newAlternates(ctx, opts.DB)

		if err != nil {
			return nil, err
		}

		d.alternates = a
	}

	return d, nil
}

// NewSourceWriter returns a go-writer.Writer which adds each GeoJSON feature written to it to the file for
// the source 'name' and to the matching placetype files. Closing it completes the source file.
func (d *ParquetDistribution) NewSourceWriter(ctx context.Context, name string) (wof_writer.Writer, error) {

	if d.closed {
		return nil, fmt.Errorf("Distribution is closed")
	}

	f, err := d.create(ctx, name)

	if err != nil {
		return nil, err
	}

	d.sources[f] = true

	wr := &sourceWriter{
		distribution: d,
		file:         f,
	}

	return wr, nil
}

// Commit adds any alternate geometries waiting for a placetype and then completes the placetype files. It should
// be called once every source writer has been closed. It returns a description of every source and placetype file
// which has been created, sorted by name.
func (d *ParquetDistribution) Commit(ctx context.Context) (distribution.InfoList, error) {

	if d.err != nil {
		return nil, fmt.Errorf("Unable to commit after a failed write, %w", d.err)
	}

	if d.alternates != nil {

		err := d.addAlternates(ctx)

		if err != nil {
			// Trying again would add some of them twice
			d.err = err
			return nil, fmt.Errorf("Failed to add alternate geometries, %w", err)
		}
	}

	for _, pt := range slices.Sorted(maps.Keys(d.placetypes)) {

		info, err := d.placetypes[pt].commit()

		if err != nil {
			return nil, err
		}

		d.completed = append(d.completed, info)
		delete(d.placetypes, pt)
	}

	completed := slices.Clone(d.completed)

	slices.SortFunc(completed, func(a, b *distribution.Info) int {
		return strings.Compare(a.Name, b.Name)
	})

	return completed, nil
}

// Abort discards any unclosed source files and any placetype files which have not been committed, ends the
// database transaction and releases any resources opened from a URI. It leaves files alone after every source
// writer has been closed and Commit has succeeded.
func (d *ParquetDistribution) Abort() {

	err := d.Close()

	if err != nil {
		slog.Warn("Failed to close distribution", "error", err)
	}
}

// Close is the same as Abort, but returns any error closing the database or the bucket. It does not complete
// any files. Subsequent calls do nothing.
func (d *ParquetDistribution) Close() error {

	if d.closed {
		return nil
	}

	d.closed = true

	for f := range d.sources {
		f.discard()
		delete(d.sources, f)
	}

	for pt, f := range d.placetypes {
		f.discard()
		delete(d.placetypes, pt)
	}

	if d.alternates != nil {
		d.alternates.close()
		d.alternates = nil
	}

	var errs []error

	// d.db is only set for a database opened from a URI
	if d.db != nil {

		err := d.db.Close()

		if err != nil {
			errs = append(errs, fmt.Errorf("Failed to close database connection, %w", err))
		}

		d.db = nil
	}

	return errors.Join(errs...)
}

func (d *ParquetDistribution) create(ctx context.Context, name string) (*distributionFile, error) {

	fname := name + ".parquet"

	// Otherwise a source file and a placetype file could overwrite each other
	if d.names[fname] {
		return nil, fmt.Errorf("More than one file would be named %s", fname)
	}

	// The file can be written to by later calls, so it must outlive 'ctx'
	wr_ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))

	// The bucket only creates the file when the writer is closed, unless 'wr_ctx' has been cancelled
	wr, err := d.bucket.NewWriter(wr_ctx, fname, nil)

	if err != nil {
		cancel()
		return nil, fmt.Errorf("Failed to create bucket writer for %s, %w", fname, err)
	}

	out := &cancelWriter{WriteCloser: wr, cancel: cancel}

	pw, err := NewWriterWithWriteCloser(ctx, out)

	if err != nil {
		cancel()
		wr.Close()
		return nil, fmt.Errorf("Failed to create writer for %s, %w", fname, err)
	}

	// Rows are limited by size, below, rather than by number
	pw.SetBatchSize(100)

	d.names[fname] = true
	return &distributionFile{name: fname, writer: pw, out: out, cancel: cancel}, nil
}

// add writes 'rec' to 'source' and to the file for each of 'placetypes'.
func (d *ParquetDistribution) add(ctx context.Context, source *distributionFile, rec *Record, placetypes []string) error {

	size := len(rec.Geometry) + len(rec.Properties)

	err := source.write(rec, size)

	if err != nil {
		return err
	}

	if source.buffered >= d.source_budget {

		err := source.flush()

		if err != nil {
			return err
		}
	}

	return d.addPlacetypes(ctx, rec, placetypes)
}

// addAlternates writes each stored alternate geometry to the placetype files for its record.
func (d *ParquetDistribution) addAlternates(ctx context.Context) error {

	unmatched := 0

	err := d.alternates.each(ctx, func(id int64, body []byte) error {

		placetypes, primary, err := d.alternates.placetypes(ctx, id)

		if err != nil {
			return err
		}

		if len(placetypes) == 0 {
			unmatched++
			return nil
		}

		rec, err := RecordFromGeoJSONBytes(body)

		if err != nil {
			return err
		}

		if primary != "" {
			rec.Placetype = primary
		}

		return d.addPlacetypes(ctx, rec, placetypes)
	})

	if err != nil {
		return err
	}

	if unmatched > 0 {
		slog.Warn("Alternate geometries without a matching record are only in their source files", "count", unmatched)
	}

	return nil
}

// addPlacetypes writes 'rec' to the file for each of 'placetypes'.
func (d *ParquetDistribution) addPlacetypes(ctx context.Context, rec *Record, placetypes []string) error {

	if !d.with_placetypes {
		return nil
	}

	size := len(rec.Geometry) + len(rec.Properties)

	for _, pt := range placetypes {

		if pt == placetype_custom {
			continue
		}

		f, exists := d.placetypes[pt]

		if !exists {

			var err error

			f, err = d.create(ctx, d.placetypes_prefix+pt)

			if err != nil {
				return err
			}

			d.placetypes[pt] = f
		}

		err := f.write(rec, size)

		if err != nil {
			return err
		}

		d.buffered += size
	}

	// Flushing only the largest file keeps row groups as big as possible
	for d.buffered > d.placetype_budget {

		var largest *distributionFile

		for _, f := range d.placetypes {
			if largest == nil || f.buffered > largest.buffered {
				largest = f
			}
		}

		d.buffered -= largest.buffered

		err := largest.flush()

		if err != nil {
			return err
		}
	}

	return nil
}

func (f *distributionFile) write(rec *Record, size int) error {

	_, err := f.writer.WriteRow(rec)

	if err != nil {
		return fmt.Errorf("Failed to write to %s, %w", f.name, err)
	}

	f.buffered += size
	f.records++
	return nil
}

func (f *distributionFile) flush() error {

	err := f.writer.Flush()

	if err != nil {
		return fmt.Errorf("Failed to flush %s, %w", f.name, err)
	}

	f.buffered = 0
	return nil
}

// commit creates the file and returns its description.
func (f *distributionFile) commit() (*distribution.Info, error) {

	// Flushing first means that a failure to write the remaining rows doesn't create a file without them
	err := f.writer.Flush()

	if err != nil {
		f.discard()
		return nil, fmt.Errorf("Failed to flush %s, %w", f.name, err)
	}

	defer f.cancel()

	err = f.writer.Close()

	if err != nil {
		return nil, fmt.Errorf("Failed to close %s, %w", f.name, err)
	}

	info := &distribution.Info{
		Name:    f.name,
		Size:    f.out.size,
		Created: time.Now().Unix(),
		Records: f.records,
	}

	return info, nil
}

func (f *distributionFile) discard() {
	// Cancelling first means that closing the writer doesn't create the file, so errors don't matter
	f.cancel()
	f.writer.Close()
}

// recordPlacetypes returns the unique values of the wof:placetype and wof:placetype_alt properties in the
// GeoJSON feature 'body'. Either property may be a string or a list.
func recordPlacetypes(body []byte) ([]string, error) {

	placetypes := make([]string, 0, 1)

	for _, path := range []string{properties.PATH_WOF_PLACETYPE, properties.PATH_WOF_PLACETYPE_ALT} {

		for _, r := range gjson.GetBytes(body, path).Array() {

			pt := r.String()

			if pt == "" || slices.Contains(placetypes, pt) {
				continue
			}

			if !re_placetype.MatchString(pt) {
				return nil, fmt.Errorf("Invalid placetype '%s'", pt)
			}

			placetypes = append(placetypes, pt)
		}
	}

	return placetypes, nil
}

// sourceWriter implements go-writer.Writer for a single source in a ParquetDistribution.
type sourceWriter struct {
	distribution *ParquetDistribution
	file         *distributionFile
	closed       bool
}

// Write adds the GeoJSON feature in 'r' to the distribution. 'key' is ignored.
func (wr *sourceWriter) Write(ctx context.Context, key string, r io.ReadSeeker) (int64, error) {

	body, err := io.ReadAll(r)

	if err != nil {
		return 0, fmt.Errorf("Failed to read %s, %w", key, err)
	}

	rec, err := RecordFromGeoJSONBytes(body)

	if err != nil {
		return 0, err
	}

	placetypes, err := recordPlacetypes(body)

	if err != nil {
		return 0, err
	}

	err = wr.distribution.add(ctx, wr.file, rec, placetypes)

	if err == nil && wr.distribution.alternates != nil {

		is_alt := gjson.GetBytes(body, properties.PATH_SRC_ALT_LABEL).String() != ""

		switch {
		case !is_alt:
			err = wr.distribution.alternates.addRecord(ctx, rec.Id, rec.Placetype, placetypes)
		case len(placetypes) == 0:
			err = wr.distribution.alternates.addGeometry(ctx, rec.Id, body)
		}
	}

	if err != nil {
		// Remembered in case the caller is ignoring errors
		wr.distribution.err = errors.Join(wr.distribution.err, err)
		return 0, err
	}

	return 1, nil
}

// WriterURI returns the name of the source file in the bucket; 'key' is ignored.
func (wr *sourceWriter) WriterURI(ctx context.Context, key string) string {
	return wr.file.name
}

// Flush writes any buffered rows of the source file.
func (wr *sourceWriter) Flush(ctx context.Context) error {
	return wr.file.flush()
}

// Close completes the source file. Subsequent calls do nothing.
func (wr *sourceWriter) Close(ctx context.Context) error {

	if wr.closed {
		return nil
	}

	wr.closed = true
	delete(wr.distribution.sources, wr.file)

	if wr.distribution.err != nil {
		wr.file.discard()
		return fmt.Errorf("Unable to complete %s after a failed write, %w", wr.file.name, wr.distribution.err)
	}

	info, err := wr.file.commit()

	if err != nil {
		return err
	}

	wr.distribution.completed = append(wr.distribution.completed, info)
	return nil
}

// SetLogger is a no-op and returns nil.
func (wr *sourceWriter) SetLogger(ctx context.Context, logger *log.Logger) error {
	return nil
}
