package parquet

import (
	"context"
	"database/sql"
	"fmt"
)

// alternates uses a database to remember the placetypes of records, and the alternate geometries which have no
// placetype of their own, until they can be matched. Everything happens in a transaction which is never
// committed. The SQL is written for SQLite.
type alternates struct {
	tx           *sql.Tx
	add_record   *sql.Stmt
	add_geometry *sql.Stmt
}

func newAlternates(ctx context.Context, db *sql.DB) (*alternates, error) {

	tx, err := db.BeginTx(ctx, nil)

	if err != nil {
		return nil, fmt.Errorf("Failed to begin transaction, %w", err)
	}

	schema := []string{
		"CREATE TABLE placetypes (id INTEGER, placetype TEXT, is_primary INTEGER, PRIMARY KEY (id, placetype))",
		"CREATE TABLE pending_alts (id INTEGER, body BLOB)",
	}

	for _, q := range schema {

		_, err := tx.ExecContext(ctx, q)

		if err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("Failed to create table, %w", err)
		}
	}

	add_record, err := tx.PrepareContext(ctx, "INSERT INTO placetypes (id, placetype, is_primary) VALUES (?, ?, ?) ON CONFLICT DO NOTHING")

	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("Failed to prepare placetype statement, %w", err)
	}

	add_geometry, err := tx.PrepareContext(ctx, "INSERT INTO pending_alts (id, body) VALUES (?, ?)")

	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("Failed to prepare alternate geometry statement, %w", err)
	}

	a := &alternates{
		tx:           tx,
		add_record:   add_record,
		add_geometry: add_geometry,
	}

	return a, nil
}

// addRecord remembers the placetypes of the record 'id'. 'primary' is its wof:placetype.
func (a *alternates) addRecord(ctx context.Context, id int64, primary string, placetypes []string) error {

	for _, pt := range placetypes {

		_, err := a.add_record.ExecContext(ctx, id, pt, pt == primary)

		if err != nil {
			return fmt.Errorf("Failed to store placetype for %d, %w", id, err)
		}
	}

	return nil
}

// addGeometry stores the alternate geometry feature 'body' for the record 'id'.
func (a *alternates) addGeometry(ctx context.Context, id int64, body []byte) error {

	_, err := a.add_geometry.ExecContext(ctx, id, body)

	if err != nil {
		return fmt.Errorf("Failed to store alternate geometry for %d, %w", id, err)
	}

	return nil
}

// placetypes returns the placetypes of the record 'id' and, if it has one, its primary placetype.
func (a *alternates) placetypes(ctx context.Context, id int64) ([]string, string, error) {

	rows, err := a.tx.QueryContext(ctx, "SELECT placetype, is_primary FROM placetypes WHERE id = ? ORDER BY is_primary DESC, placetype", id)

	if err != nil {
		return nil, "", fmt.Errorf("Failed to query placetypes for %d, %w", id, err)
	}

	defer rows.Close()

	placetypes := make([]string, 0, 1)
	primary := ""

	for rows.Next() {

		var pt string
		var is_primary bool

		err := rows.Scan(&pt, &is_primary)

		if err != nil {
			return nil, "", fmt.Errorf("Failed to scan placetype for %d, %w", id, err)
		}

		if is_primary && primary == "" {
			primary = pt
		}

		placetypes = append(placetypes, pt)
	}

	err = rows.Err()

	if err != nil {
		return nil, "", fmt.Errorf("Failed to read placetypes for %d, %w", id, err)
	}

	return placetypes, primary, nil
}

// each calls 'fn' for every stored alternate geometry, in the order they were added.
func (a *alternates) each(ctx context.Context, fn func(id int64, body []byte) error) error {

	rows, err := a.tx.QueryContext(ctx, "SELECT id, body FROM pending_alts ORDER BY rowid")

	if err != nil {
		return fmt.Errorf("Failed to query alternate geometries, %w", err)
	}

	defer rows.Close()

	for rows.Next() {

		var id int64
		var body []byte

		err := rows.Scan(&id, &body)

		if err != nil {
			return fmt.Errorf("Failed to scan alternate geometry, %w", err)
		}

		err = fn(id, body)

		if err != nil {
			return err
		}
	}

	err = rows.Err()

	if err != nil {
		return fmt.Errorf("Failed to read alternate geometries, %w", err)
	}

	return nil
}

func (a *alternates) close() {
	// Nothing is ever committed, so there is nothing to lose
	a.tx.Rollback()
}
