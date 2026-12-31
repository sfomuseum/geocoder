# House Style

_Note: This document was originally written by machines. It has been reviewed and approved by humans._

This document captures the coding, layout, and documentation conventions used in this package. It is a guide for keeping new code consistent with the rest of the repository—boring, readable code is preferred over cleverness.

**Optimize for the person reading, debugging, and maintaining the code.** Prefer a few extra lines of straightforward code to a compact expression that requires the reader to unpack several operations.

These conventions apply equally to production code, tests, and code examples in documentation.

## Contents

* [Naming](#naming)
* [Readability and whitespace](#readability-and-whitespace)
* [Error handling](#error-handling)
* [HTTP handlers](#http-handlers)
* [Data structures and concurrency](#data-structures-and-concurrency)
* [Testing](#testing)
* [Documentation](#documentation)

## Naming

* Use **`snake_case`** for local variables and package-level flag variables:

  ```go
  parent_id, err := properties.ParentId(body)
  iterator_uri := cli_reader.IteratorURI(propagate_iterator_uri, propagate_reader_uri)
  ```

* Keep standard Go `PascalCase` for exported types, functions, methods, and struct fields.
* Use short, plain names for loop and error variables (`err`, `rec`, `id`, `wr`, `ex`, `fs`, `qs`).

## Readability and whitespace

* Prefer **boring, straightforward code** over clever Go one-liners.
* Multiple lines and extra whitespace are encouraged. Leave a blank line after the opening brace of a function and between logical steps.
* Do not declare variables or make assignments in `if` or `switch` headers. Write the assignment on its own line, leave a blank line, then check the result:

  ```go
  body, err := rec.ReadAllAndClose()

  if err != nil {
      return fmt.Errorf("Failed to read '%s', %w", rec.Path, err)
  }
  ```

* Avoid chaining operations in a single expression. Name intermediate results so each step can be inspected independently. For example, when reading a GeoJSON feature:

  ```go
  id_rsp := gjson.GetBytes(body, "properties.wof:id")
  id := id_rsp.String()

  if id != expected {
      return fmt.Errorf("Expected ID %s, got %s", expected, id)
  }
  ```

* Prefer direct function calls over callbacks, maps of functions, or higher-order functions when the sequence of operations is known at compile time. Extract shared steps and keep the differences explicit at each call site.
* Declare collections before iterating over them. Give the collection a name rather than putting a literal in the `range` clause:

  ```go
  paths := []string{
      "properties.sfomuseum:placetype",
      "properties.wof:placetype",
  }

  for _, path := range paths {
      value := gjson.GetBytes(body, path)
      fmt.Println(path, value)
  }
  ```

* Add comments only where the intent isn't obvious (for example, why writers are only closed on success).

## Error handling

* Wrap returned errors with `%w` and start messages with a capital letter (commonly `"Failed to ..."` or `"Unable to ..."`):

  ```go
  return fmt.Errorf("Failed to create writer for '%s', %w", writer_uri, err)
  ```

* Do not silently ignore errors that affect control flow or correctness (including `iter.Close()` and `writers.Close(ctx)`).
* When multiple concurrent operations can fail, collect and return them with `errors.Join`.
* Return `ctx.Err()` when a context is canceled.

## HTTP handlers

* Name handler parameters `(rsp http.ResponseWriter, req *http.Request)`.
* Use `github.com/aaronland/go-http/v5/slog` (imported as `http_slog`) for logging inside handlers. `LoggerWithRequest(req, nil)` adds request details to the default logger. Pass additional fields such as record IDs and errors as key-value pairs rather than formatting them into the message.

  ```go
  func handleRecord(rsp http.ResponseWriter, req *http.Request) {

      logger := http_slog.LoggerWithRequest(req, nil)
      ctx := req.Context()
      id := req.PathValue("id")
      rec, err := loadRecord(ctx, id)

      if err != nil {
          logger.Error("Failed to load record", "id", id, "error", err)
          http.Error(rsp, "Failed to load record.", http.StatusInternalServerError)
          return
      }

      enc := json.NewEncoder(rsp)
      err = enc.Encode(rec)

      if err != nil {
          logger.Error("Failed to write record", "error", err)
      }
  }
  ```

## Data structures and concurrency

* Prefer explicit initialization with `make(...)` and `new(...)`:

  ```go
  errs := make([]error, 0)
  visited := make(map[int64]bool)
  mu := new(sync.Mutex)
  wg := new(sync.WaitGroup)
  ```

* Use `sync.Mutex` rather than `sync.RWMutex` when you only ever call `Lock()` and `Unlock()`.
* Protect shared state accessed across iterator callbacks or goroutines with a mutex, and expose safe getters when callers may read counters concurrently (for example `Traveler.GetStep()`).

## Testing

* Keep tests self-contained using `t.TempDir()`, minimal inline GeoJSON fixtures, and local `fs://` / `repo://` readers and writers (or tiny in-memory fakes).
* Include `"wof:repo"` and `"src:geom"` on fixtures passed through the `whosonfirst://` exporter.
* Run relevant package tests with the race detector:

  ```sh
  go test -race ./path/to/package/...
  ```

## Documentation

* Write concept docs in `docs/<TOPIC>.md` in plain, accessible language, followed by concise Go examples and summary tables.
* Link new docs from `docs/README.md`.
* Keep command-specific READMEs next to their code in `cmd/sfom-<name>/README.md`. Link to longer topic guides under `docs/` rather than duplicating them.
