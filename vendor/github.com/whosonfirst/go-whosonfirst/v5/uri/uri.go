package uri

import (
	"fmt"
	_ "log"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/whosonfirst/go-whosonfirst/v5/sources"
)

// URIArgs is a struct indicating whether or not a URI is considered an alternate geometry and specific details if it is.
type URIArgs struct {
	// IsAlternate is a boolean value indicating whether or not a URI is considered an alternate geometry.
	IsAlternate bool `json:"is_alternate"`
	// AltGeom is a *AltGeom struct containing details about an alternate geometry. It may be nil if IsAlternate is false.
	AltGeom *AltGeom `json:"alternate_geometry"`
}

// AltGeom is a struct containing details about an alternate geometry.
type AltGeom struct {
	// Source is the source of the alternate geometry. This value SHOULD be set and match a corresponding entry in the whosonfirst/whosonfirst-sources repository.
	Source string `json:"source"`
	// Function is the labeled function for the alternate geometry. This value MAY be a controlled value relative to `Source`.
	Function string `json:"function"`
	// Extras is a list of optional strings to append to the alternate geometry's URI.
	Extras []string `json:"extras,omitempty"`
	// Strict is a boolean value indicating whether String requires `Source` to have a corresponding entry in the whosonfirst/whosonfirst-sources repository.
	Strict bool `json:"strict"`
}

// String returns the label for an alternate geometry: its source, function and extras joined by "-". An empty source
// becomes "unknown". It returns an error if the label contains a path separator or NUL byte, since labels are used
// in filenames. If Strict is true it also returns an error if the source is empty or unknown.
func (a *AltGeom) String() (string, error) {

	source := a.Source

	if a.Strict && source == "" {
		return "", fmt.Errorf("Missing source argument for alternate geometry")
	}

	if source == "" {
		source = "unknown"

	}

	if a.Strict && !sources.IsValidSource(source) {
		return "", fmt.Errorf("Invalid or unknown source argument for alternate geometry")
	}

	parts := []string{
		source,
	}

	if a.Function != "" {
		parts = append(parts, a.Function)
	}

	for _, ex := range a.Extras {
		parts = append(parts, ex)
	}

	alt_str := strings.Join(parts, "-")

	if strings.ContainsAny(alt_str, "/\\\x00") {
		return "", fmt.Errorf("Invalid characters in alternate geometry label %q", alt_str)
	}

	return alt_str, nil
}

// NewDefaultURIArgs returns URI arguments for a primary geometry.
func NewDefaultURIArgs() *URIArgs {

	alt_geom := &AltGeom{}

	u := URIArgs{
		IsAlternate: false,
		AltGeom:     alt_geom,
	}

	return &u
}

// NewAlternateURIArgs returns URI arguments for an alternate geometry using source, function, and extras.
func NewAlternateURIArgs(source string, function string, extras ...string) *URIArgs {

	alt_geom := &AltGeom{
		Source:   source,
		Function: function,
		Extras:   extras,
	}

	u := URIArgs{
		IsAlternate: true,
		AltGeom:     alt_geom,
	}

	return &u
}

// NewAlternateURIArgsFromAltLabel parses label into URI arguments for an alternate geometry. The label is not
// validated and the error is always nil.
func NewAlternateURIArgsFromAltLabel(label string) (*URIArgs, error) {

	parts := strings.Split(label, "-")

	if len(parts) < 1 {
		return nil, fmt.Errorf("Invalid alt label")
	}

	source := parts[0]
	function := ""
	extras := make([]string, 0)

	if len(parts) > 1 {
		function = parts[1]
	}

	if len(parts) > 2 {
		extras = parts[2:]
	}

	uri_args := NewAlternateURIArgs(source, function, extras...)
	return uri_args, nil
}

// See also: https://github.com/whosonfirst/whosonfirst-cookbook/blob/master/how_to/creating_alt_geometries.md

// Id2Fname converts a Who's On First ID and an optional URIArgs instance in to a filename. 'args' is ignored unless
// exactly one instance is passed.
func Id2Fname(id int64, args ...*URIArgs) (string, error) {

	str_id := strconv.FormatInt(id, 10)
	parts := []string{str_id}

	if len(args) == 1 {

		uri_args := args[0]

		if uri_args.IsAlternate {

			alt_str, err := uri_args.AltGeom.String()

			if err != nil {
				return "", err
			}

			parts = append(parts, "alt")
			parts = append(parts, alt_str)
		}

	}

	str_parts := strings.Join(parts, "-")

	fname := str_parts + ".geojson"
	return fname, nil
}

// Id2Path converts a Who's On First ID in to the directory tree that would contain that ID, splitting it in to groups
// of up to three digits. The error is always nil.
func Id2Path(id int64) (string, error) {

	parts := []string{}
	input := strconv.FormatInt(id, 10)

	for len(input) > 3 {

		chunk := input[0:3]
		input = input[3:]
		parts = append(parts, chunk)
	}

	if len(input) > 0 {
		parts = append(parts, input)
	}

	path := filepath.Join(parts...)
	return path, nil
}

// Id2RelPath converts a Who's On First ID and an optional URIArgs instance in to a relative path for that ID. This method joins the output of the `Id2Path` and `Id2Fname` methods.
func Id2RelPath(id int64, args ...*URIArgs) (string, error) {

	fname, err := Id2Fname(id, args...)

	if err != nil {
		return "", err
	}

	root, err := Id2Path(id)

	if err != nil {
		return "", err
	}

	rel_path := filepath.Join(root, fname)
	return rel_path, nil
}

// Id2AbsPath converts a Who's On First ID and an optional URIArgs instance in to an absolute path or URL for that ID. This method joins `root` and the output of the `Id2RelPath` method, with a "/" if `root` can be parsed as a URL and using filepath.Join otherwise.
func Id2AbsPath(root string, id int64, args ...*URIArgs) (string, error) {

	rel, err := Id2RelPath(id, args...)

	if err != nil {
		return "", err
	}

	var abs_path string

	// because filepath.Join will screw up scheme URIs
	// (20170124/thisisaaronland)

	_, err = url.Parse(root)

	if err == nil {

		if !strings.HasSuffix(root, "/") {
			root += "/"
		}

		abs_path = root + rel

	} else {
		abs_path = filepath.Join(root, rel)
	}

	return abs_path, nil
}
