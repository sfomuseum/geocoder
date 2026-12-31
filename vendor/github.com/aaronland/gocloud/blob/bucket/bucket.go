package bucket

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	gc_blob "gocloud.dev/blob"
)

// re_scheme matches strings which start with a URI scheme. Anything else is a local path.
var re_scheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

// OpenBucket is a local helper function to open a gocloud.dev/blob Bucket URI and ensuring
// that files will not be written with their corresponding metdata (`.attrs`) files.
//
// 'bucket_uri' may also be a local path, in which case characters like "#" and "%" are part of the path
// and anything after the first "?" is the query string. Use a percent-encoded file:// URI for paths
// containing "?". It may also be cwd:// for the current working directory, or cwd:///{PATH} for a
// folder inside it.
func OpenBucket(ctx context.Context, bucket_uri string) (*gc_blob.Bucket, error) {

	u, err := parseBucketURI(bucket_uri)

	if err != nil {
		return nil, err
	}

	if u.Scheme == "cwd" {

		// Otherwise "folder" in cwd://folder or cwd:folder would be silently ignored
		if u.Host != "" || u.Opaque != "" {
			return nil, fmt.Errorf("Invalid bucket URI '%s', use cwd:///{PATH} for a folder in the current directory", bucket_uri)
		}

		cwd, err := os.Getwd()

		if err != nil {
			return nil, fmt.Errorf("Failed to derive current working directory, %w", err)
		}

		u.Scheme = "file"
		u.Path = filepath.Join(cwd, u.Path)
	}

	if allowsToSkipMetadata(u) {

		q := u.Query()

		if q.Get("metadata") != "skip" {
			q.Set("metadata", "skip")
			u.RawQuery = q.Encode()
		}
	}

	bucket_uri = u.String()

	return gc_blob.OpenBucket(ctx, bucket_uri)
}

// parseBucketURI parses 'bucket_uri', converting local paths to file:// URLs.
func parseBucketURI(bucket_uri string) (*url.URL, error) {

	if re_scheme.MatchString(bucket_uri) {

		u, err := url.Parse(bucket_uri)

		if err != nil {
			return nil, fmt.Errorf("Failed to parse bucket URI, %w", err)
		}

		return u, nil
	}

	path, query, _ := strings.Cut(bucket_uri, "?")

	abs_path, err := filepath.Abs(path)

	if err != nil {
		return nil, fmt.Errorf("Failed to derive absolute path, %w", err)
	}

	u := &url.URL{
		Scheme:   "file",
		Path:     abs_path,
		RawQuery: query,
	}

	return u, nil
}

// allowsToSkipMetadata returns a boolean value indicating whether or not the blob opener for
// 'u' supports the '?metadata=skip' parameter
func allowsToSkipMetadata(u *url.URL) bool {

	allowed := false

	allowed_schemes := []string{
		"file",
	}

	scheme := u.Scheme

	if slices.Contains(allowed_schemes, scheme) {
		allowed = true
	}

	return allowed
}
