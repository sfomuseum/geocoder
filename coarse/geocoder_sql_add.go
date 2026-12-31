package coarse

import (
	"context"
	db_sql "database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
	_ "modernc.org/sqlite/vec"

	geocoder_sql "github.com/sfomuseum/geocoder/coarse/sql"
)

// AddRecord queues rec in memory and flushes the batch once batch_size records are buffered.
func (g *SQLGeocoder) AddRecord(ctx context.Context, rec *Record) error {

	g.mu.Lock()
	defer g.mu.Unlock()

	g.records = append(g.records, rec)

	if len(g.records) >= g.batch_size {

		err := g.addRecords(ctx, g.records...)

		if err != nil {
			return err
		}

		g.records = make([]*Record, 0)
	}

	return nil
}

func (g *SQLGeocoder) addRecords(ctx context.Context, records ...*Record) error {

	logger := slog.Default()
	records_count := len(records)
	logger.Debug("Add bulk records", "count", records_count)

	tx, err := g.db.BeginTx(ctx, &db_sql.TxOptions{
		Isolation: db_sql.LevelDefault,
		ReadOnly:  false,
	})

	if err != nil {
		return fmt.Errorf("Failed to begin transaction, %w", err)
	}

	t1 := time.Now()
	committed := false

	defer func() {
		if !committed {
			tx.Rollback()

			for _, rec := range records {
				g.hash_cache.Delete(rec.Id)
			}
		}

		logger.Debug("Time to bulk index records", "count", records_count, "time", time.Since(t1))
	}()

	// Prepared statements

	rec_stq := fmt.Sprintf("INSERT OR REPLACE INTO %s (id, parent_id, name, placetype, latitude, longitude, country, inception, cessation, hierarchies, is_current, population_rank, record_hash) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", g.tableName("records"))
	rec_st, err := tx.Prepare(rec_stq)

	if err != nil {
		return fmt.Errorf("Failed to prepare records statement, %w", err)
	}

	defer rec_st.Close()

	child_tables := []string{
		g.tableName("placetypes_alt"),
		g.tableName("ancestors"),
		g.tableName("bounds"),
		g.tableName("tokens"),
	}

	child_del_stmts := make([]*db_sql.Stmt, len(child_tables))

	for i, tbl := range child_tables {
		del_q := fmt.Sprintf("DELETE FROM %s WHERE record_id = ?", tbl)
		del_st, err := tx.Prepare(del_q)

		if err != nil {
			return fmt.Errorf("Failed to prepare delete statement for %s, %w", tbl, err)
		}

		defer del_st.Close()
		child_del_stmts[i] = del_st
	}

	pt_stq := fmt.Sprintf("INSERT INTO %s (record_id, placetype) VALUES(?, ?)", g.tableName("placetypes_alt"))
	pt_st, err := tx.Prepare(pt_stq)

	if err != nil {
		return fmt.Errorf("Failed to prepare placetypes statement, %w", err)
	}

	defer pt_st.Close()

	anc_stq := fmt.Sprintf("INSERT INTO %s (record_id, ancestor_id) VALUES(?, ?)", g.tableName("ancestors"))
	anc_st, err := tx.Prepare(anc_stq)

	if err != nil {
		return fmt.Errorf("Failed to prepare ancestors statement, %w", err)
	}

	defer anc_st.Close()

	bounds_stq := fmt.Sprintf("INSERT INTO %s (minx, miny, maxx, maxy, record_id) VALUES(?, ?, ?, ?, ?)", g.tableName("bounds"))
	bounds_st, err := tx.Prepare(bounds_stq)

	if err != nil {
		return fmt.Errorf("Failed to prepare bounds statement, %w", err)
	}

	defer bounds_st.Close()

	date_stq := fmt.Sprintf("INSERT OR REPLACE INTO %s (record_id, start_outer, start_inner, end_inner, end_outer) VALUES (?, ?, ?, ?, ?)", g.tableName("dates"))
	date_st, err := tx.Prepare(date_stq)

	if err != nil {
		return fmt.Errorf("Failed to prepare dates statement, %w", err)
	}

	defer date_st.Close()

	tok_stq := fmt.Sprintf("INSERT INTO %s (record_id, token, lang, tag) VALUES(?, ?, ?, ?)", g.tableName("tokens"))
	tok_st, err := tx.Prepare(tok_stq)

	if err != nil {
		return fmt.Errorf("Failed to prepare token statement, %w", err)
	}

	defer tok_st.Close()

	emb_table := g.tableName("embeddings")

	vec_del_stq := fmt.Sprintf("DELETE FROM %s WHERE rowid = ?", emb_table)
	vec_del_st, err := tx.Prepare(vec_del_stq)

	if err != nil {
		return fmt.Errorf("Failed to prepare vector delete statement, %w", err)
	}

	defer vec_del_st.Close()

	var vec_q string

	switch g.vector_compression {
	case geocoder_sql.SQLiteVecQuantizeCompression:
		vec_q = fmt.Sprintf("INSERT OR REPLACE INTO %s (rowid, embedding) VALUES (?, vec_quantize_binary(?))", emb_table)
	case geocoder_sql.SQLiteVecMatroyshkaCompression:
		vec_q = fmt.Sprintf("INSERT OR REPLACE INTO %s (rowid, embedding) VALUES (?, vec_normalize(vec_slice(?, 0, %d)))", emb_table, geocoder_sql.SQLiteMatroyshkaDimensions)
	case geocoder_sql.SQLiteVecDefaultCompression:
		vec_q = fmt.Sprintf("INSERT OR REPLACE INTO %s (rowid, embedding) VALUES (:id, :vector)", emb_table)
	default:
		return fmt.Errorf("Invalid or unsupported compression, '%s'", g.vector_compression)
	}

	vec_st, err := tx.Prepare(vec_q)

	if err != nil {
		return fmt.Errorf("Failed to prepare vector statement, %w", err)
	}

	defer vec_st.Close()

	vrec_q := fmt.Sprintf("INSERT OR REPLACE INTO %s (id, record_id, model, language, tag) VALUES (?, ?, ?, ?, ?)", g.tableName("embeddings_records"))
	vrec_st, err := tx.Prepare(vrec_q)

	if err != nil {
		return fmt.Errorf("Failed to prepare vector record statement, %w", err)
	}

	defer vrec_st.Close()

	// Calculate current max ID

	g.identifier_mu.Lock()

	q := fmt.Sprintf("SELECT COALESCE(MAX(id), 0) FROM %s", g.tableName("identifiers"))
	row := tx.QueryRowContext(ctx, q)

	var max_id int64
	err = row.Scan(&max_id)

	if err != nil {
		g.identifier_mu.Unlock()
		return err
	}

	if max_id > 0 {
		atomic.StoreInt64(&g.identifier_counter, max_id)
	}

	g.identifier_mu.Unlock()

	logger.Info("Processing records", "remaining", records_count)

	pending_ids := make(map[string]int64)

	for record_i, rec := range records {

		if ctx.Err() != nil {
			return ctx.Err()
		}

		rec_logger := logger.With("counter", fmt.Sprintf("%d/%d", record_i+1, records_count), "id", rec.Id)
		rec_logger.Debug("Process (add) record")

		record_id, record_is_new, err := g.storeIdentifier(ctx, tx, rec.Id, pending_ids)

		if err != nil {
			return err
		}

		parent_id, _, err := g.storeIdentifier(ctx, tx, rec.ParentId, pending_ids)

		if err != nil {
			return err
		}

		seen_others := make(map[string]struct{})
		ancestor_ids := make([]int64, 0)
		seen_ancestors := make(map[int64]struct{})

		for _, hier := range rec.Hierarchies {
			for _, other_id := range hier {
				_, seen := seen_others[other_id]

				if seen {
					continue
				}

				seen_others[other_id] = struct{}{}

				anc_id, _, err := g.storeIdentifier(ctx, tx, other_id, pending_ids)

				if err != nil {
					rec_logger.Error("Failed to store identifier for other ID", "other", other_id, "error", err)
					continue
				}

				_, seen_anc := seen_ancestors[anc_id]

				if !seen_anc {
					seen_ancestors[anc_id] = struct{}{}
					ancestor_ids = append(ancestor_ids, anc_id)
				}
			}
		}

		if !record_is_new {
			for i, del_st := range child_del_stmts {
				_, err = del_st.ExecContext(ctx, record_id)

				if err != nil {
					return fmt.Errorf("Failed to clear %s rows for record %d, %w", child_tables[i], record_id, err)
				}
			}
		}

		enc_hierarchies, err := json.Marshal(rec.Hierarchies)

		if err != nil {
			return fmt.Errorf("Failed to marshal hierarchies, %w", err)
		}

		var record_hash string

		cached_hash, has_cached_hash := g.hash_cache.LoadAndDelete(rec.Id)

		if has_cached_hash {
			record_hash = cached_hash.(string)
		} else {
			computed_hash, err := rec.Hash()

			if err != nil {
				return fmt.Errorf("Failed to hash record, %w", err)
			}

			record_hash = computed_hash
		}

		var lat float64
		var lon float64

		if rec.Centroid != nil {
			lat = rec.Centroid.Lat()
			lon = rec.Centroid.Lon()
		}

		_, err = rec_st.ExecContext(ctx, record_id, parent_id, rec.Name, rec.Placetype, lat, lon, rec.Country, rec.Inception, rec.Cessation, string(enc_hierarchies), rec.IsCurrent, rec.PopulationRank, record_hash)

		if err != nil {
			rec_logger.Error("Failed to create record row", "error", err)
			return err
		}

		for _, pt := range rec.PlacetypeAlt {
			_, err = pt_st.ExecContext(ctx, record_id, pt)

			if err != nil {
				return fmt.Errorf("Failed to execute placetype statement, %w", err)
			}
		}

		for _, anc_id := range ancestor_ids {
			_, err = anc_st.ExecContext(ctx, record_id, anc_id)

			if err != nil {
				return fmt.Errorf("Failed to execute ancestors statement, %w", err)
			}
		}

		for _, b := range rec.Bounds {
			_, err = bounds_st.ExecContext(ctx, b.Min.X(), b.Min.Y(), b.Max.X(), b.Max.Y(), record_id)

			if err != nil {
				return fmt.Errorf("Failed to execute bounds statement, %w", err)
			}
		}

		start_outer, start_inner, end_inner, end_outer := rec.DateRanges()

		if start_outer != nil || start_inner != nil || end_inner != nil || end_outer != nil {
			var so db_sql.NullInt64
			var si db_sql.NullInt64
			var ei db_sql.NullInt64
			var eo db_sql.NullInt64

			if start_outer != nil {
				so = db_sql.NullInt64{Int64: start_outer.Unix(), Valid: true}
			}

			if start_inner != nil {
				si = db_sql.NullInt64{Int64: start_inner.Unix(), Valid: true}
			}

			if end_inner != nil {
				ei = db_sql.NullInt64{Int64: end_inner.Unix(), Valid: true}
			}

			if end_outer != nil {
				eo = db_sql.NullInt64{Int64: end_outer.Unix(), Valid: true}
			}

			_, err = date_st.ExecContext(ctx, record_id, so, si, ei, eo)

			if err != nil {
				return fmt.Errorf("Failed to insert dates, %w", err)
			}
		}

		for lang, tag_tokens := range rec.Tokens {
			for tag, tokens := range tag_tokens {
				_, err = tok_st.ExecContext(ctx, record_id, strings.Join(tokens, " "), lang, tag)

				if err != nil {
					return fmt.Errorf("Failed to execute token statement, %w", err)
				}
			}
		}

		if len(rec.VectorEmbeddings) > 0 {
			rec_logger.Debug("Add vector embeddings", "count embeddings", len(rec.VectorEmbeddings))

			for _, v := range rec.VectorEmbeddings {
				for _, e := range v.Embeddings {
					enc_e, err := geocoder_sql.SerializeFloat32(e.Embeddings)

					if err != nil {
						return fmt.Errorf("Failed to serialize embeddings, %w", err)
					}

					var vrec_id int64

					if record_is_new {
						new_id := snowflake_node.Generate()
						vrec_id = new_id.Int64()
					} else {
						existing_id, err := g.uidForVectorRecord(ctx, tx, record_id, v.Model, e.Language, e.Tag)

						if err != nil {
							return fmt.Errorf("Failed to derive UID for vector record, %w", err)
						}

						vrec_id = existing_id

						_, err = vec_del_st.ExecContext(ctx, vrec_id)

						if err != nil {
							return fmt.Errorf("Failed to delete row (%d) from embeddings, %w", vrec_id, err)
						}
					}

					switch g.vector_compression {
					case geocoder_sql.SQLiteVecDefaultCompression:
						_, err = vec_st.ExecContext(ctx, db_sql.Named("id", vrec_id), db_sql.Named("vector", enc_e))
					default:
						_, err = vec_st.ExecContext(ctx, vrec_id, enc_e)
					}

					if err != nil {
						return fmt.Errorf("Failed to add embeddings, %w", err)
					}

					_, err = vrec_st.ExecContext(ctx, vrec_id, record_id, v.Model, e.Language, e.Tag)

					if err != nil {
						return fmt.Errorf("Failed to add vector record row, %w", err)
					}
				}
			}
		}
	}

	err = tx.Commit()

	if err != nil {
		return fmt.Errorf("Failed to commit transaction, %w", err)
	}

	committed = true

	for str_id, int_id := range pending_ids {
		g.identifier_cache.Store(str_id, int_id)
		g.identifier_str_cache.Store(int_id, str_id)
	}

	return nil
}
