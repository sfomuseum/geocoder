package query

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/aaronland/go-pagination/countable"
	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
	"github.com/sfomuseum/geocoder"
	"github.com/sfomuseum/geocoder/coarse"
	"github.com/sfomuseum/go-csvdict/v2"
	"github.com/sfomuseum/go-edtf/unix"
	"github.com/sfomuseum/go-embeddings"
)

// Run parses the default flag set and runs the query command.
func Run(ctx context.Context) error {
	fs := DefaultFlagSet()
	return RunWithFlagSet(ctx, fs)
}

// RunWithFlagSet derives options from fs and runs the query command.
func RunWithFlagSet(ctx context.Context, fs *flag.FlagSet) error {

	opts, err := OptionsFromFlagSet(ctx, fs)

	if err != nil {
		return err
	}

	return RunWithOptions(ctx, opts)
}

// RunWithOptions executes a geocoding query and writes results in the configured output format.
func RunWithOptions(ctx context.Context, opts *Options) error {

	if opts.Verbose {
		slog.SetLogLoggerLevel(slog.LevelDebug)
		slog.Debug("Verbose logging enabled")
	}

	if opts.Geocoder == nil {
		return fmt.Errorf("Missing geocoder")
	}

	defer opts.Geocoder.Close()

	if opts.Query == "" {
		return fmt.Errorf("Missing query.")
	}

	req := &coarse.QueryRequest{
		Query: opts.Query,
	}

	if len(opts.Placetypes) > 0 {
		req.Placetype = opts.Placetypes
	}

	if len(opts.Countries) > 0 {
		req.Country = opts.Countries
	}

	if len(opts.BelongsTo) > 0 {
		for _, id := range opts.BelongsTo {
			if !coarse.IsMachineTag(id) {
				slog.Warn("Using -belongs-to identifier without machine tag syntax", "id", id, "example", "wof:id=85834637")
			}
		}
		req.BelongsTo = opts.BelongsTo
	}

	if opts.Lang != "" {
		req.Lang = opts.Lang
	}

	if opts.LangTag != "" {
		req.Tag = opts.LangTag
	}

	if opts.Bounds != "" {

		bounds, err := geocoder.StringBoundsToOrbBounds(opts.Bounds)

		if err != nil {
			return fmt.Errorf("Failed to create bounds, %w", err)
		}

		req.Bounds = bounds
	}

	if opts.DateStarts != "" {

		ok, ranges, err := unix.DeriveRanges(opts.DateStarts)

		if err != nil {
			return fmt.Errorf("Failed to derive ranges for starts date, %w", err)
		}

		if !ok {
			return fmt.Errorf("Unable to derive a range for start date.")
		}

		req.DateStarts = ranges
	}

	if opts.DateEnds != "" {

		ok, ranges, err := unix.DeriveRanges(opts.DateEnds)

		if err != nil {
			return fmt.Errorf("Failed to derive ranges for ends date, %w", err)
		}

		if !ok {
			return fmt.Errorf("Unable to derive a range for end date.")
		}

		req.DateEnds = ranges
	}

	if opts.Source != "" {
		req.Source = opts.Source
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(opts.QueryTimeout)*time.Second)
	defer cancel()

	// START OF...

	if opts.EmbeddingsSearch {

		if opts.Embedder == nil {
			return fmt.Errorf("Missing embedder")
		}

		emb_req := &embeddings.EmbeddingsRequest{
			Id:   req.Query,
			Body: []byte(req.Query),
		}

		if opts.EmbeddingsModel != "" {
			emb_req.Model = opts.EmbeddingsModel
		}

		emb_rsp, err := opts.Embedder.TextEmbeddings(ctx, emb_req)

		if err != nil {
			return fmt.Errorf("Failed to derive text embeddings for query, %w", err)
		}

		req.QueryEmbeddings = emb_rsp.Embeddings()
	}

	// END OF...

	// To do: derive options from URI constructor...
	pg_opts, err := countable.NewCountableOptions()

	if err != nil {
		return fmt.Errorf("Failed to create pagination options, %w", err)
	}

	pg_opts.PerPage(opts.PerPage)
	pg_opts.Pointer(opts.Page)

	rsp, pg_rsp, err := opts.Geocoder.Query(ctx, req, pg_opts)

	if err != nil {
		return fmt.Errorf("Failed to query database, %w", err)
	}

	slog.Info("Query results", "total", pg_rsp.Total(), "page", pg_rsp.Page(), "pages", pg_rsp.Pages())

	switch opts.Mode {
	case "geojson":

		fc := geojson.NewFeatureCollection()
		fc.Features = rsp

		enc := json.NewEncoder(os.Stdout)
		err = enc.Encode(fc)

		if err != nil {
			return fmt.Errorf("Failed to encode response, %w", err)
		}

	case "csv":

		csv_wr, err := csvdict.NewWriter(os.Stdout)

		if err != nil {
			return fmt.Errorf("Failed to create CSV writer, %w", err)
		}

		for _, f := range rsp {

			row := feature2csv(f)
			csv_wr.WriteRow(row)
		}

		csv_wr.Flush()

	default:

		tw := new(tabwriter.Writer)
		tw.Init(os.Stdout, 1, 8, 1, '\t', 0)

		cols := []string{
			"rank",
			"id",
			"label",
			"placetype",
			"latitude",
			"longitude",
			"is current",
			"inception",
			"cessation",
		}

		fmt.Println("")
		fmt.Fprintln(tw, strings.Join(cols, "\t"))

		for _, f := range rsp {

			row := feature2csv(f)

			vals := make([]string, len(cols))

			for i, k := range cols {
				vals[i] = row[k]
			}

			fmt.Fprintln(tw, strings.Join(vals, "\t"))
		}

		tw.Flush()
	}

	return nil
}

func feature2csv(f *geojson.Feature) map[string]string {

	all_pt := []string{
		f.Properties.MustString("wof:placetype", ""),
	}

	alt_pt, ok := f.Properties["wof:placetype_alt"]

	if ok {

		switch v := alt_pt.(type) {
		case []string:
			all_pt = append(all_pt, v...)
		default:
			// pass
		}
	}

	lat := 0.0
	lon := 0.0

	if orb_geom := f.Geometry; orb_geom != nil {
		if pt, ok := orb_geom.(orb.Point); ok {
			lat = pt.Lat()
			lon = pt.Lon()
		}
	}

	return map[string]string{
		"rank":       fmt.Sprintf("%v", f.Properties["geocoder:rank"]),
		"id":         f.Properties.MustString("geocoder:id", ""),
		"label":      f.Properties.MustString("geocoder:label", ""),
		"placetype":  strings.Join(all_pt, "; "),
		"latitude":   strconv.FormatFloat(lat, 'g', -1, 64),
		"longitude":  strconv.FormatFloat(lon, 'g', -1, 64),
		"is current": fmt.Sprintf("%v", f.Properties["mz:is_current"]),
		"inception":  f.Properties.MustString("edtf:inception", ""),
		"cessation":  f.Properties.MustString("edtf:cessation", ""),
	}

}
