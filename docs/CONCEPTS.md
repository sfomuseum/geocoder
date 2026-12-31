# Concepts

_Note: This document was originally written by machines. It has been reviewed and approved by humans._

This document explains the core ideas behind `sfomuseum/geocoder` in plain, practical terms. It assumes technical familiarity with software and databases, but does not require deep background in geospatial engineering or Who's On First internals.

## What Is a "Coarse" Geocoder?

A **geocoder** turns a place name (like `"Brooklyn"` or `"Terminal 3"`) into structured geographic data: a stable identifier, coordinates (a centroid), a bounding box, and a human-readable label.

A **coarse** geocoder intentionally stops short of street addresses. It works at the level of named places—countries, regions, counties, cities, neighbourhoods, airports, and architectural wings/terminals—rather than `"123 Main St"`. It also does **no semantic query parsing**: searching for `"Los Angeles CA"` does not automatically extract `"CA"` as a state filter. Callers pass explicit filters instead.

This minimalist design trades "magic" for predictability, speed, and a single self-contained SQLite database that can be copied, embedded, or served over HTTP.

## Why Historical Places Matter

Most commercial geocoders treat geography as a snapshot of the present. Cultural heritage institutions (like SFO Museum) need to ask questions about places that changed, moved, were renamed, or no longer exist—for example:

* *"Terminal 3 at SFO as it existed in 2019–2020"* (before subsequent renovations superseded that record).
* *"Yugoslavia"* (historical countries that have been superseded by modern nations).

To support this, `geocoder` preserves **superseded records** when indexed with `-exclude-superseded=false`, stores **EDTF (Extended Date/Time Format)** inception and cessation dates, and lets queries filter by date ranges and `is_current` status.

## The Unified `Record` Model

Although `geocoder` was built primarily for **Who's On First (WOF)** data, it does not store raw WOF GeoJSON directly. Instead, every source is converted into a single internal `coarse.Record` shape containing:

* **String identifier (`geocoder:id`) and parent (`geocoder:parent_id`)**: Arbitrary strings rather than numeric IDs (for example, `wof:id=101751119` or `tgn:id=7012014`). This avoids ID collisions when mixing multiple gazetteers (such as WOF, Getty TGN, or OpenPOIs) in the same database.
* **Primary name, country, placetype, and alternate placetypes**: For example, a terminal might have primary placetype `wing` and alternate placetype `terminal`.
* **Hierarchies**: One or more maps of placetype to ancestor identifier, used both for ancestor filtering (`belongs-to`) and for generating fully qualified display labels (e.g., `"Brooklyn, New York, New York, US"`).
* **Centroid and bounding boxes**: A point for map display and one or more bounding boxes (e.g., one per polygon in a `MultiPolygon`) for spatial filtering.
* **Dates and currency**: EDTF `inception` and `cessation` strings plus `is_current` (`1` current, `0` not current, `-1` unknown).
* **Tokenized names and concordances**: Grouped by 3-letter language code (e.g., `eng`, `fas`, `jpn`) and WOF name tag (`preferred`, `official`, `variant`, `colloquial`, `historical`, `unknown`, `concordances`).
* **Optional vector embeddings**: Dense numeric vectors grouped by model, language, and tag for experimental semantic search.

## String IDs Outside, Integer IDs Inside

External callers always see string identifiers like `wof:id=85922583`. Internally, SQLite maps every unique string identifier to a compact 64-bit integer in the `identifiers` table.

All relational tables (`records`, `tokens`, `ancestors`, `bounds`, `dates`, `placetypes_alt`, `embeddings_records`) join on those integer IDs. This keeps the database smaller and joins faster than repeating long strings everywhere—trading roughly 20–25% extra storage for the flexibility to mix arbitrary data sources.

## Placetypes, Hierarchies, and Labels

A place's **placetype** classifies what kind of thing it is (`country`, `region`, `locality`, `borough`, `neighbourhood`, `campus`, `wing`, `custom`, etc.). Ranking uses placetype order as a tie-breaker so major administrative areas and neighbourhoods surface cleanly above obscure matches.

A place's **hierarchy** records the chain of places that contain it. At query time, `geocoder` walks those ancestor IDs to build a human-readable `geocoder:label` such as `"San Francisco International Airport, San Francisco, California, US"`.

## Name Tags and Concordances

A single place can have dozens of names across languages and contexts. `geocoder` preserves both the **language** (3-letter code) and the **tag** (classification). When ranking text matches, tag priority orders matches roughly as:

1. `concordances`
2. `preferred`
3. `official`
4. `variant`
5. `colloquial`
6. `historical`
7. `unknown`

Concordances (external IDs such as GeoNames or Wikidata keys) are normalized from `key:value` into `key__value` tokens under `eng` / `concordances`, allowing exact lookup via the same full-text search index.

## Text Search vs. Vector Embeddings

`geocoder` supports two search modes against the same database:

* **Full-text search (FTS5)**: Default, fast, exact/prefix matching on normalized, tokenized place names in any Unicode script. Best for known names, acronyms, and concordances.
* **Vector embeddings search (`sqlite-vec`)**: Experimental semantic search using cosine/distance similarity over pre-computed embeddings. Helpful for loose or conceptual queries (e.g., `"sfba"` or `"mont royal"`), but slower to index and dependent on an external embedder (such as Ollama on the server or `wllama` in the browser).

## Deployment Shapes

* **Local CLI (`wof-coarse-geocoder-query`)**: Queries a SQLite file directly on disk.
* **HTTP server (`wof-coarse-geocoder-server`)**: Exposes `POST /api/query/` returning GeoJSON plus pagination metadata, and optionally serves the built-in demo UI and JavaScript components.
* **Embedded filesystem (`x/fs` + `*-fs` binaries)**: Bundles a small SQLite database directly inside the Go binary via `modernc.org/sqlite/vfs`—practical for focused collections (tens of megabytes) on serverless platforms like AWS Lambda, not for planet-scale databases (~6–8 GB).
* **Remote HTTP VFS (`x/vfs`)**: Reads byte ranges of a hosted SQLite database over HTTP. Works for local experimentation without downloading gigabytes upfront, but is too slow for production serverless functions.
