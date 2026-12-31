# go-parquet

Opinionated Go package for working with Parquet files.

## Motivation

This is not a general purpose Parquet package. Its main functions are:

```
Iterate[T any](ctx context.Context, uris ...string) iter.Seq2[*T, error]
```

Which is designed to iterate over a series of URIs which may be local files on disk or remote files served over HTTP(S).

There are also functions to look up records by the value of their `id` column, which may be a string or an integer:

```
FindRecordById[T any, K Id](uri string, id K) (T, error)
FindRecordByIdAll[T any, K Id](uri string, id K) ([]T, error)
```

Lookups use the file's bloom filters and page index, when present, to avoid reading data which can't match.

And

```
NewWriter[T any](ctx context.Context, uri string) (*ParquetWriter[T], error)
```

Which mimics the `parquet-go/parquet-go.GenericWriter` but buffers rows and writes them in batches.

I have copy-pasted these functions in to different packages enough times that it seemed worth putting them in a common `import`-able package of their own.

## Remote files

Remote files are read with HTTP range requests, so that looking up a record doesn't require downloading the whole file. If a server does not support range requests then the file is downloaded in to memory as it is read.

Use `OpenURIWithOptions` to pass a `context.Context`, a custom `http.Client` or a limit on the size of files which may be downloaded in full. WASM targets support only the context, which is checked when the file is opened.

```
r, size, err := parquet.OpenURIWithOptions(ctx, "https://example.com/records.parquet", &parquet.OpenOptions{
	MaxDownloadBytes: 100 * 1024 * 1024,
})
```

## Memory use

`Iterate` reads records in batches rather than loading whole files into memory. For remote files this is only true of servers which support range requests.

A writer holds rows in memory until they are written out as a row group, which by default only happens when it is closed. To limit memory use call `Flush` periodically, or pass any `parquet-go` writer options to the constructor:

```
wr, err := parquet.NewWriter[Record](ctx, "records.parquet", parquet_go.MaxRowsPerRowGroup(50000))
```

Rows are buffered before being passed to `parquet-go`. The size of that buffer (10,000 rows by default) can be changed with `SetBatchSize`.