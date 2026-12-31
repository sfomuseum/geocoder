package coarse

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
	"github.com/whosonfirst/go-whosonfirst/v5/hierarchies"
)

type ancestorLabelInfo struct {
	name      string
	placetype string
	country   string
}

func sqlPlaceholders(count int) string {

	if count <= 0 {
		return ""
	}

	return strings.Repeat("?,", count-1) + "?"
}

func (g *SQLGeocoder) assignExtraBatch(ctx context.Context, features []*geojson.Feature) {

	if len(features) == 0 {
		return
	}

	record_ids := make([]int64, 0, len(features))
	seen_records := make(map[int64]struct{})

	id_lookup_set := make(map[int64]struct{})
	id_lookup_list := make([]int64, 0, len(features)*2)

	add_id := func(id int64) {
		_, ok := id_lookup_set[id]

		if !ok {
			id_lookup_set[id] = struct{}{}
			id_lookup_list = append(id_lookup_list, id)
		}
	}

	for _, f := range features {
		rec_id, ok := f.ID.(int64)

		if ok {
			_, seen := seen_records[rec_id]

			if !seen {
				seen_records[rec_id] = struct{}{}
				record_ids = append(record_ids, rec_id)
			}
		}

		prop_id, ok := f.Properties["geocoder:id"].(int64)

		if ok {
			add_id(prop_id)
		}

		parent_id, ok := f.Properties["geocoder:parent_id"].(int64)

		if ok {
			add_id(parent_id)
		}
	}

	str_ids, err := g.retrieveStringIdentifiersBatch(ctx, id_lookup_list)

	if err != nil {
		slog.Error("Failed to retrieve string identifiers", "error", err)
	}

	bounds_map, err := g.retrieveBoundsBatch(ctx, record_ids)

	if err != nil {
		slog.Warn("Failed to retrieve bounds", "error", err)
	}

	placetypes_map, err := g.retrievePlacetypesAltBatch(ctx, record_ids)

	if err != nil {
		slog.Warn("Failed to retrieve placetypes alt", "error", err)
	}

	ancestor_ids_per_feature := make([][]string, len(features))
	ancestor_set := make(map[string]struct{})
	ancestor_list := make([]string, 0)

	for i, f := range features {
		prop_id, ok := f.Properties["geocoder:id"].(int64)

		if ok {
			str_id, exists := str_ids[prop_id]

			if exists {
				f.Properties["geocoder:id"] = str_id
			}
		}

		parent_id, ok := f.Properties["geocoder:parent_id"].(int64)

		if ok {
			str_parent, exists := str_ids[parent_id]

			if exists {
				f.Properties["geocoder:parent_id"] = str_parent
			}
		}

		f_hiers := f.Properties.MustString("geocoder:hierarchies", "")

		if f_hiers == "" {
			f.Properties["geocoder:hierarchies"] = make([]map[string]string, 0)
			continue
		}

		var str_hiers []map[string]string
		err = json.Unmarshal([]byte(f_hiers), &str_hiers)

		if err != nil {
			slog.Warn("Failed to unmarshal hierarchies", "id", f.ID, "error", err)
			continue
		}

		f.Properties["geocoder:hierarchies"] = str_hiers

		if len(str_hiers) == 0 {
			continue
		}

		str_pt := f.Properties.MustString("wof:placetype", "")
		str_parent := f.Properties.MustString("geocoder:parent_id", "")

		label_opts := &hierarchies.AncestorIdsForLabelOptionsGeneric[string]{
			Hierarchies: str_hiers,
			Placetype:   str_pt,
			ParentId:    str_parent,
		}

		name_ids := hierarchies.AncestorIdsForLabelGeneric[string](label_opts)
		ancestor_ids_per_feature[i] = name_ids

		for _, anc_id := range name_ids {
			_, seen := ancestor_set[anc_id]

			if !seen {
				ancestor_set[anc_id] = struct{}{}
				ancestor_list = append(ancestor_list, anc_id)
			}
		}
	}

	ancestor_labels, err := g.retrieveAncestorLabelsBatch(ctx, ancestor_list)

	if err != nil {
		slog.Warn("Failed to retrieve ancestor labels", "error", err)
	}

	for i, f := range features {
		name_ids := ancestor_ids_per_feature[i]
		name := f.Properties.MustString("geocoder:name", "")

		if len(name_ids) > 0 {
			labels := []string{name}

			for _, anc_id := range name_ids {
				info, exists := ancestor_labels[anc_id]

				if !exists {
					continue
				}

				if info.placetype == "country" {
					labels = append(labels, info.country)
				} else {
					labels = append(labels, info.name)
				}
			}

			f.Properties["geocoder:label"] = strings.Join(labels, ", ")
		} else if name != "" {
			f.Properties["geocoder:label"] = name
		}

		rec_id, ok := f.ID.(int64)

		if !ok {
			continue
		}

		alt_pt, has_alt := placetypes_map[rec_id]

		if has_alt && len(alt_pt) > 0 {
			f.Properties["wof:placetype_alt"] = alt_pt
		}

		bound, has_bound := bounds_map[rec_id]

		if has_bound {
			f.BBox = geojson.NewBBox(bound)
		}
	}
}

func (g *SQLGeocoder) retrieveStringIdentifiersBatch(ctx context.Context, ids []int64) (map[int64]string, error) {

	results := make(map[int64]string, len(ids))

	if len(ids) == 0 {
		return results, nil
	}

	missing := make([]int64, 0)

	for _, id := range ids {
		cached, ok := g.identifier_str_cache.Load(id)

		if ok {
			results[id] = cached.(string)
			continue
		}

		missing = append(missing, id)
	}

	if len(missing) == 0 {
		return results, nil
	}

	args := make([]any, len(missing))

	for i, id := range missing {
		args[i] = id
	}

	q := fmt.Sprintf("SELECT id, identifier FROM %s WHERE id IN (%s)", g.tableName("identifiers"), sqlPlaceholders(len(missing)))
	rows, err := g.db.QueryContext(ctx, q, args...)

	if err != nil {
		return results, err
	}

	defer rows.Close()

	for rows.Next() {
		var id int64
		var identifier string
		err := rows.Scan(&id, &identifier)

		if err != nil {
			return results, err
		}

		results[id] = identifier
		g.identifier_str_cache.Store(id, identifier)
		g.identifier_cache.Store(identifier, id)
	}

	return results, rows.Err()
}

func (g *SQLGeocoder) retrieveBoundsBatch(ctx context.Context, record_ids []int64) (map[int64]orb.Bound, error) {

	results := make(map[int64]orb.Bound, len(record_ids))

	if len(record_ids) == 0 {
		return results, nil
	}

	args := make([]any, len(record_ids))

	for i, id := range record_ids {
		args[i] = id
	}

	q := fmt.Sprintf("SELECT record_id, MIN(minx), MIN(miny), MAX(maxx), MAX(maxy) FROM %s WHERE record_id IN (%s) GROUP BY record_id", g.tableName("bounds"), sqlPlaceholders(len(record_ids)))
	rows, err := g.db.QueryContext(ctx, q, args...)

	if err != nil {
		return results, err
	}

	defer rows.Close()

	for rows.Next() {
		var rec_id int64
		var minx float64
		var miny float64
		var maxx float64
		var maxy float64

		err := rows.Scan(&rec_id, &minx, &miny, &maxx, &maxy)

		if err != nil {
			return results, err
		}

		results[rec_id] = orb.Bound{
			Min: orb.Point{minx, miny},
			Max: orb.Point{maxx, maxy},
		}
	}

	return results, rows.Err()
}

func (g *SQLGeocoder) retrievePlacetypesAltBatch(ctx context.Context, record_ids []int64) (map[int64][]string, error) {

	results := make(map[int64][]string, len(record_ids))

	if len(record_ids) == 0 {
		return results, nil
	}

	args := make([]any, len(record_ids))

	for i, id := range record_ids {
		args[i] = id
	}

	q := fmt.Sprintf("SELECT record_id, placetype FROM %s WHERE record_id IN (%s)", g.tableName("placetypes_alt"), sqlPlaceholders(len(record_ids)))
	rows, err := g.db.QueryContext(ctx, q, args...)

	if err != nil {
		return results, err
	}

	defer rows.Close()

	for rows.Next() {
		var rec_id int64
		var pt string
		err := rows.Scan(&rec_id, &pt)

		if err != nil {
			return results, err
		}

		results[rec_id] = append(results[rec_id], pt)
	}

	return results, rows.Err()
}

func (g *SQLGeocoder) retrieveAncestorLabelsBatch(ctx context.Context, str_ids []string) (map[string]ancestorLabelInfo, error) {

	results := make(map[string]ancestorLabelInfo, len(str_ids))

	if len(str_ids) == 0 {
		return results, nil
	}

	args := make([]any, len(str_ids))

	for i, id := range str_ids {
		args[i] = id
	}

	q := fmt.Sprintf("SELECT i.identifier, r.name, r.placetype, r.country FROM %s i JOIN %s r ON r.id = i.id WHERE i.identifier IN (%s)", g.tableName("identifiers"), g.tableName("records"), sqlPlaceholders(len(str_ids)))
	rows, err := g.db.QueryContext(ctx, q, args...)

	if err != nil {
		return results, err
	}

	defer rows.Close()

	for rows.Next() {
		var identifier string
		var info ancestorLabelInfo
		err := rows.Scan(&identifier, &info.name, &info.placetype, &info.country)

		if err != nil {
			return results, err
		}

		results[identifier] = info
	}

	return results, rows.Err()
}
