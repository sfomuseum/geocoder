# How It Works

_Note: This document was originally written by machines. It has been reviewed and approved by humans._

This document traces the concrete mechanics of indexing, storing, querying, and serving data in `sfomuseum/geocoder`.

## 1. Database Schema

The SQLite schema is defined as embedded `.sqlite.schema` templates in `coarse/sql/`.

| Table | Purpose | Key Columns |
| :--- | :--- | :--- |
| `identifiers` | Maps external string IDs to compact integer IDs | `id` (INTEGER), `identifier` (TEXT PRIMARY KEY) |
| `records` | Core place record and serialized metadata | `id` (PK), `parent_id`, `name`, `placetype`, `country`, `latitude`, `longitude`, `is_current`, `inception`, `cessation`, `hierarchies` (JSON), `population_rank`, `record_hash` |
| `tokens` | Normalized name tokens per language and tag | `row_id` (PK), `record_id`, `lang`, `tag`, `token` |
| `tokens_fts` | FTS5 virtual table indexing `tokens` | `token`, `lang` (`content='tokens'`, `content_rowid='row_id'`, `unicode61 remove_diacritics 0 tokenchars '_'`, `prefix='3 5 8'`) |
| `ancestors` | Flattened containment pairs for `belongs-to` | `record_id`, `ancestor_id` |
| `placetypes_alt` | Alternate placetypes (`wof:placetype_alt`) | `record_id`, `placetype` |
| `bounds` | Enclosing bounding boxes per record/polygon | `rowid`, `minx`, `maxx`, `miny`, `maxy`, `record_id` |
| `dates` | Unix timestamp bounds derived from EDTF dates | `record_id` (PK), `start_outer`, `start_inner`, `end_inner`, `end_outer` |
| `embeddings_records` | Metadata linking vector rows back to places | `id` (PK, Snowflake ID), `record_id`, `model`, `language`, `tag` |
| `embeddings` | `sqlite-vec` `vec0` virtual table for vectors | `rowid` (matches `embeddings_records.id`), `embedding float[N]` |

### Index Juggling (`pre_index` / `post_index`)

Bulk indexing millions of records is dramatically faster without maintaining secondary indexes and FTS5 structures row-by-row:

1. **`PreIndex`** runs `coarse/sql/pre_index.sqlite.schema`, dropping FTS5 triggers, `tokens_fts`, and secondary indexes.
2. Records are inserted in batches inside SQLite transactions (default batch size: `5000`).
3. **`Flush`** writes any remaining buffered records.
4. **`PostIndex`** runs `coarse/sql/post_index.sqlite.schema`: deduplicates `ancestors` and `placetypes_alt` via table rebuild (`CREATE TABLE *_new` + `INSERT INTO ... SELECT ... GROUP BY` + `DROP TABLE` + `ALTER TABLE ... RENAME TO`), recreates all indexes (including covering indexes on `tokens` and `bounds`), creates and populates `tokens_fts`, installs `AFTER INSERT` / `AFTER DELETE` triggers, runs `PRAGMA optimize`, and optimizes `tokens_fts`.

## 2. Tokenization & Normalization (`placeholder/tokenize.go`)

Before indexing or querying, text passes through `placeholder.Normalize`:

1. **ASCII fast-path (`IsASCII`)**: skips UTF-8 sanitization and NFKC normalization when every byte is `< 0x80`.
2. **Invalid UTF-8 sanitization**: replaces malformed bytes with `U+FFFD` (`strings.ToValidUTF8`) before NFKC normalization (non-ASCII only).
3. **NFKC Unicode normalization** (`golang.org/x/text/unicode/norm`, non-ASCII only).
4. **Punctuation replacement & apostrophe folding**: all Unicode punctuation becomes a space, curly apostrophes (`’`) fold to straight apostrophes (`'`), and straight apostrophes are preserved.
5. **Whitespace collapsing & trimming**: collapses repeated spaces via `strings.Join(strings.Fields(input), " ")` so `Normalize` is idempotent for all byte sequences.

`placeholder.Tokenize` then lowercases tokens and—when the first token starts with a "major-to-minor" script character (Hebrew, Arabic, Korean, Cyrillic, etc.)—reverses the token order to improve FTS5 ranking behavior.

Diacritics are intentionally preserved in FTS5 (`remove_diacritics 0`), and `_` is treated as a token character so normalized machine tags (`key__value`) remain searchable as single tokens.

## 3. Indexing Pipeline

### Who's On First (`app/coarse/index` + `whosonfirst/`)

1. Flags and `GEOCODER_*` environment variables are parsed into `index.Options`.
2. Unless disabled, iterator query parameters are rewritten to exclude `properties.edtf:deprecated=.*`, `properties.wof:superseded_by=.*`, and `properties.mz:is_funky=1`.
3. Each non-alternate GeoJSON document is converted via `whosonfirst.NewCoarseGeocoderRecord`:
   * Extracts ID, parent ID, name, placetype, alternate placetypes, country, `is_current`, population rank, centroid, and bounding boxes (one per polygon for `MultiPolygon`, otherwise the geometry's bound).
   * Normalizes legacy 2012 EDTF open/unspecified markers via `ensureValidEDTF`.
   * Parses language tags (`ParseLangTag`) with an in-memory `sync.Map` cache, falling back to `_x_` splitting when RFC 5646 parsing fails.
   * Tokenizes and sorts names per `(lang, tag)` so SHA-256 `Record.Hash()` values are deterministic.
   * Indexes `wof:name` as `preferred` and optional `wof:label` as `label` for full-text search. Each original value independently uses `eng` if entirely ASCII or `und` otherwise. Terms are merged with existing tokens for the same `(lang, tag)` and deduplicated.
   * Converts concordances to `key__value` tokens under `eng` / `concordances`.
   * Prefixes record, parent, and hierarchy IDs with `wof:id=`.
   * If an embedder is configured, generates one embedding per unique name set per `(lang, tag)` using a bounded worker pool (5 workers) and an optional Ristretto cache.
4. Null Island records (`0, 0`) are skipped when `-exclude-nullisland` is enabled.
5. When `-fresh=false`, `HasRecordHashChanged` skips unchanged records, and `-prune` removes existing rows before re-indexing changed ones.
6. `SQLGeocoder.AddRecord` buffers records and calls `addRecords` every `batch_size` (5000) records.

### Batch Insertion (`coarse/geocoder_sql_add.go`)

Inside a single SQLite transaction, `addRecords`:

1. Prepares reusable statements for `records`, `placetypes_alt`, `ancestors`, `bounds`, `dates`, `tokens`, `embeddings` (delete + upsert), and `embeddings_records`.
2. Syncs `identifier_counter` from `SELECT COALESCE(MAX(id), 0) FROM identifiers`.
3. Iterates sequentially through the batch, assigning integer IDs via `storeIdentifier` (which returns `is_new` and stages newly created IDs in a transaction-local `pending_ids` map promoted to `identifier_cache` and `identifier_str_cache` only after `tx.Commit()` succeeds), clearing existing child rows (`placetypes_alt`, `ancestors`, `bounds`, `tokens`) only when `!record_is_new`, and deduplicating hierarchy/ancestor IDs with maps.
4. Inserts the record row, alternate placetypes, deduplicated ancestor IDs, bounding boxes, EDTF-derived Unix date boundaries (parsed once each in `Record.DateRanges()`), tokens, and any vector embeddings (generating Snowflake IDs directly when `record_is_new` is `true`, and otherwise looking up/deleting existing `embeddings_records` rows first).
5. Commits the transaction, or rolls back on any error.

### Getty TGN (`cmd/wof-coarse-geocoder-index-tgn`)

Indexing TGN XML archives runs in two passes:

1. Populates a temporary SQLite lookup table `(id, name, parent_id, placetype)` for ancestor traversal.
2. Walks the archive again, mapping TGN placetypes (`x/tgn/placetypes.json`), countries (`x/tgn/countries.json`), languages (`x/tgn/languages.json`), and BCE/CE years (`TgnToEdtfYear`, shifting negative years by `+1` for astronomical year zero) into `coarse.Record` values prefixed with `tgn:id=`.

## 4. Query Pipeline (`coarse/geocoder_sql_query.go`)

1. **Query mode selection**:
   * **Text query** (empty `QueryEmbeddings`): trims input, rejects queries exceeding `max_query_bytes = 512`, enforces `min_query_length` (2 runes via `utf8.RuneCountInString` on both trimmed input and sanitized terms before quoting/`*`), prepares the FTS5 string via `prepareQuery` (normalizing, capping at `max_query_terms = 32`, keeping letters/numbers/marks/apostrophes, double-quoting every sanitized term so FTS5 keywords like `AND`/`OR`/`NOT`/`NEAR`, hyphens, and apostrophes are treated as literals, and appending `*` to the final term for prefix matching; machine tags translate `:` → `_`, `=` → `__`, strip unsafe characters, and are double-quoted). Joins `tokens_fts → tokens → records` with `WHERE f.token MATCH ?`.
   * **Vector query** (non-empty `QueryEmbeddings`): serializes the float32 slice as a little-endian binary BLOB via `geocoder_sql.SerializeFloat32` and uses a CTE `WITH vector_matches AS (SELECT rowid, distance FROM embeddings WHERE embedding MATCH ? AND k = ?)` (default `k = 50`), joining `embeddings_records → records`. Note that `k` is applied before outer SQL `WHERE` filters.
2. **Dynamic joins & `EXISTS` filters**: `dates` and `source` (`identifiers`) are joined only when requested; `placetypes_alt`, `ancestors`/`identifiers`, and `bounds` use short-circuiting `EXISTS (SELECT 1 FROM ...)` subqueries to avoid row amplification before `GROUP BY r.id`. Filters are collected in a slice and joined with `AND`.
   * `source` escapes SQL `LIKE` wildcards (`\`, `%`, `_`) and uses `ESCAPE '\'`.
   * `lang` / `tag` filter `t.lang` / `t.tag` for text queries and `er.language` / `er.tag` for vector queries.
3. **Grouping & ranking**: Groups by `r.id` and sorts by:
   1. `is_current` (`1` first, `-1` second, `0` last).
   2. Relevance (`MIN(f.rank)` + best token tag priority for text; `MIN(vm.distance)` for vector).
   3. `population_rank DESC`.
   4. Placetype specificity (`microhood`/`neighbourhood` → `borough` → `locality` → … → `country` → `empire`).
4. **Pagination**: Computes total matches via `COUNT(*) OVER() as total_count` (or skips it with `0 as total_count` when `QueryRequest.OmitTotalCount` is `true`) and slices with `LIMIT`/`OFFSET` (guarding `(page - 1) * per_page` against `int64` overflow).
5. **Hydration (`assignExtraBatch`)**: Across the returned page of GeoJSON `Feature` values, batches lookups into four flat `IN (?, ...)` queries (string identifiers via cache + DB, bounds, alternate placetypes, and ancestor names via `identifiers JOIN records`), then assigns `geocoder:id`, `geocoder:parent_id`, `geocoder:label` (falling back to `geocoder:name` when there are no ancestors), `wof:placetype_alt`, and `bbox` in memory.

## 5. HTTP API & Demo UI

`app/coarse/server` mounts:

* `POST /api/query/` (optionally under `-prefix`): handled by `http/api.CoarseGeocoderHandler`. Accepts form-encoded POST parameters (`query`, `query-embeddings`, `country`, `belongs-to`, `placetype`, `lang`, `tag`, `bounds`, `date-starts`, `date-ends`, `source`, `page`), enforces `http.MaxBytesReader` (`8 KB` for text-only servers, `32 KB` when `AllowQueryEmbeddings` is enabled, returning `413`), sets `X-Content-Type-Options: nosniff`, enforces `QueryTimeout`, and returns `{ "pagination": ..., "results": <FeatureCollection> }`. Go callers can also set `QueryRequest.OmitTotalCount` to skip `COUNT(*) OVER()`.
* `/` and `/map.json` (when `-demo` is set): serves the embedded `http/www/demo` app using Leaflet and MarkerCluster.

Optional client-side vector search loads `wllama.js`, `wllama.wasm`, and `bert-bge-small/ggml-model-f16.gguf` in the browser (`http/www/demo/javascript/embeddings.js`) to compute embeddings locally and submit them as `query-embeddings`.

## 6. Virtual Filesystems (`x/fs` and `x/vfs`)

* **`x/fs`**: Embeds a SQLite database into the binary via `go:embed` and opens it read-only through `modernc.org/sqlite/vfs`.
* **`x/vfs`**: Implements `fs.FS` (`RemoteHTTPFS`) and `fs.File` / `io.ReaderAt` / `io.Seeker` (`HTTPFile`) using HTTP `HEAD` (for `Content-Length`, rejecting negative values) and `Range: bytes=...` `GET` requests, backed by a bounded LRU cache of 64 KB aligned blocks (`defaultMaxBlocks = 128`). If a server ignores `Range` and returns `200 OK`, leading bytes before the block's `start` offset are discarded (up to a 16 MB fallback cap) before reading the requested block.
