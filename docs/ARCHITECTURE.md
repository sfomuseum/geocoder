# Architecture

_Note: This document was originally written by machines. It has been reviewed and approved by humans._

This document is for Go developers working with or extending `sfomuseum/geocoder`. It explains how the packages fit together, the main extension points, and the practical trade-offs to keep in mind when reading or modifying the code.

## High-Level Shape

Think of the repository in four layers:

1. **Core contract (`coarse/`)**: Defines `Geocoder`, `Record`, `QueryRequest`, and the SQLite-backed `SQLGeocoder` implementation.
2. **Schema & storage helpers (`coarse/sql/`, `x/fs/`, `x/vfs/`, `x/vec/`)**: Embedded SQLite schemas, `sqlite-vec` serialization helpers, and virtual filesystem adapters.
3. **Data source adapters (`whosonfirst/`, `placeholder/`, `x/tgn/`)**: Pure-ish transformation packages that turn raw place data into `coarse.Record` values and normalized search tokens.
4. **Applications & entry points (`app/`, `cmd/`, `http/`, `javascript/`)**: Reusable flag/option/run packages wrapped by thin `cmd/` binaries, plus the HTTP API handler and browser demo/components.

## Repository Layout

| Path | Responsibility |
| :--- | :--- |
| `coarse/` | `Geocoder` interface, driver roster (`RegisterGeocoder` / `NewGeocoder`), `Record`, `QueryRequest`, `SQLGeocoder`, and `NullGeocoder` |
| `coarse/sql/` | Embedded `.sqlite.schema` templates, `sfomuseum/go-database/sql` table wrappers, `SQLiteTables()`, and `sqlite-vec` helpers |
| `placeholder/` | Unicode normalization and tokenization (`Normalize`, `Tokenize`) |
| `whosonfirst/` | Who's On First GeoJSON → `coarse.Record` conversion, EDTF cleanup, and cached RFC 5646 / `_x_` language tag parsing |
| `x/tgn/` | Embedded JSON lookup maps and helpers for Getty TGN placetypes, countries, languages, and BCE/CE years |
| `x/vec/` | Default embedder URI, model name, and embedding dimensionality constants |
| `x/fs/` | `go:embed` filesystem for bundling a SQLite DB into `*-fs` binaries |
| `x/vfs/` | HTTP range-request `fs.FS` implementation for querying remote SQLite files |
| `app/coarse/{index,query,server}/` | Shared `flags.go`, `options.go`, and `Run*` entry points used by `cmd/` |
| `cmd/` | Thin CLI and server binaries (`wof-coarse-geocoder-index`, `-query`, `-server`, `-fs`, `-tgn`, etc.) |
| `http/api/` | `CoarseGeocoderHandler` (`POST /api/query/`) returning `APIResponse` |
| `http/www/demo/` | Embedded Leaflet demo UI and optional `wllama` client-side embeddings |
| `javascript/` & `dist/` | Reusable browser components (`query`, `geotag`, `georeference`, `L.control.geocoder`) and minified bundles |

## Key Go Interfaces & Types

### `coarse.Geocoder`

All indexing and querying flows through a single interface in `coarse/geocoder.go`:

* **Lifecycle**: `PreIndex(ctx)`, `Flush(ctx)`, `PostIndex(ctx)`, `Close()`.
* **Writes / checks**: `AddRecord(ctx, *Record)`, `RemoveRecord(ctx, id)`, `RecordExists(ctx, id)`, `HasRecordHashChanged(ctx, *Record)`.
* **Reads**: `Query(ctx, *QueryRequest, pagination.Options) ([]*geojson.Feature, pagination.Results, error)`.

### Driver Registration (`go-roster/v2`)

Like `database/sql`, geocoder backends register themselves via `init()` using the generic, concurrency-safe `aaronland/go-roster/v2` registry:

* `var geocoder_registry = roster.NewRegistry[Geocoder]()`
* `type GeocoderInitializationFunc = roster.Factory[Geocoder]`
* `coarse.MustRegisterGeocoder(ctx, "sql", NewSQLGeocoder)`
* `coarse.MustRegisterGeocoder(ctx, "null", NewNullGeocoder)`

Callers construct a backend from a URI with `coarse.NewGeocoder(ctx, uri)`. New backends follow the same pattern: implement `Geocoder`, register a scheme, and import the package.

### `app/` Option Pattern

Each tool under `app/coarse/` separates:

* `flags.go`: builds a `*flag.FlagSet` via `DefaultFlagSet()`.
* `options.go`: parses flags and `GEOCODER_*` env vars via `OptionsFromFlagSet(ctx, fs)` and resolves URIs into concrete interfaces (`Geocoder`, `iterate.Iterator`, `embeddings.Embedder`).
* `<cmd>.go`: implements `Run`, `RunWithFlagSet`, and `RunWithOptions`.

This keeps `cmd/*/main.go` minimal and makes the tools easy to embed directly in other Go programs.

## Adding a New Data Source

To index a dataset other than Who's On First or TGN:

1. Construct a `*coarse.Record` with a namespaced string `Id` and `ParentId` (e.g., `"mysrc:id=123"`) so IDs never collide with other sources.
2. Tokenize names using `placeholder.Tokenize` and store them under `Tokens[lang3][tag]` (sorted for stable `Record.Hash()` values).
3. Populate `Hierarchies` using the same namespaced string IDs so `belongs-to` and label generation resolve cleanly.
4. Call `gc.PreIndex(ctx)`, loop `gc.AddRecord(ctx, rec)`, then finish with `gc.Flush(ctx)` and `gc.PostIndex(ctx)`.

## Concurrency & Database Access Notes

* **Single SQLite connection (`SetMaxOpenConns(1)`)**: Both `NewSQLGeocoder` and `NewSQLGeocoderWithFS` cap open connections to `1`. SQLite allows only one writer at a time, and limiting connections avoids `SQLITE_BUSY` errors and keeps in-memory `:memory:` databases consistent.
* **Sequential batch writes in `SQLGeocoder.addRecords`**: Uses a single `*sql.Tx` and prepared statements (`rec_st`, `pt_st`, `anc_st`, `bounds_st`, `date_st`, `tok_st`, `vec_del_st`, `vec_st`, `vrec_st`) in a sequential loop (default `DEFAULT_BATCH_SIZE` is `5000`). Re-indexing a record clears its child rows (`placetypes_alt`, `ancestors`, `bounds`, `tokens`) before re-inserting so updates don't duplicate rows. `bulk_workers` / `BulkWorkers` are retained for API compatibility but unused by the sequential writer.
* **Bidirectional identifier cache & hash cache**: `identifier_cache` (`string → int64`) and `identifier_str_cache` (`int64 → string`) are populated on lookup and after batch `tx.Commit()` succeeds (new batch IDs are staged in a transaction-local `pending_ids` map so rollbacks never pollute the caches). `hash_cache` reuses the SHA-256 hash computed in `HasRecordHashChanged` when the record is subsequently written in `addRecords`, and deletes batch entries on rollback (tracked via `committed`).
* **Vector query `k` caveat**: In `SQLGeocoder.Query`, the `sqlite-vec` `vector_matches` CTE selects the top `k` (default `50`) global nearest neighbors *before* outer SQL `WHERE` filters are applied. Vectors are stored and queried as little-endian binary BLOBs via `geocoder_sql.SerializeFloat32`.
* **Embedded DB filenames (`x/fs`)**: `cmd/wof-coarse-geocoder-query-fs` expects `sfomuseum_arch.db` and `cmd/wof-coarse-geocoder-server-fs` expects `sfomuseum_wof.db`.
* **Batched query hydration (`assignExtraBatch`)**: `Query` hydrates the returned page using four flat `IN (?, ...)` helper queries (`retrieveStringIdentifiersBatch`, `retrieveBoundsBatch`, `retrievePlacetypesAltBatch`, `retrieveAncestorLabelsBatch`) instead of per-feature N+1 lookups.
* **Hardcoded Snowflake node**: `coarse/geocoder_sql.go` initializes `snowflake.NewNode(1)`. This is safe for a single writer process, but concurrent writers sharing one database would risk `embeddings_records.id` collisions.
* **SQLite pragmas**: `NewSQLGeocoder` configures `SYNCHRONOUS=OFF`, `FOREIGN_KEYS=OFF`, `JOURNAL_MODE=MEMORY`, and `TEMP_STORE=MEMORY` for fast bulk indexing. For long-lived mutable databases where crash durability matters, override or tighten these settings.
* **No build-time CGO requirement**: SQLite and `sqlite-vec` come from `modernc.org/sqlite` (pure Go), which simplifies cross-compilation and embedding.

## Testing & Fuzzing

Run unit tests with the race detector:

```sh
go test -race ./coarse/... ./http/api/... ./placeholder/... ./whosonfirst/... ./x/tgn/... ./x/vfs/...
```

Four Go fuzz suites exercise untrusted string parsing and FTS5 query construction (`FuzzPrepareQueryFTS5`, `FuzzNormalizeAndTokenize`, `FuzzStringBoundsToOrbBounds`, and `FuzzParseLangTag`). Run all of them via:

```sh
make fuzz            # default FUZZTIME=10s per target
make fuzz FUZZTIME=30s
```
