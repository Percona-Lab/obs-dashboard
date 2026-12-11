package store

import (
	"database/sql"

	"github.com/percona/obs-dashboard/internal/model"
)

// LoadProducts returns the stored products ordered by position.
func LoadProducts(db *sql.DB) ([]model.Product, error) {
	rows, err := db.Query(`SELECT id, label, unit_label FROM products ORDER BY position`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Product
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(&p.ID, &p.Label, &p.UnitLabel); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SaveProducts replaces all stored products with list, in order, in one transaction.
func SaveProducts(db *sql.DB, list []model.Product) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM products`); err != nil {
		return err
	}
	for i, p := range list {
		if _, err := tx.Exec(
			`INSERT INTO products (id, label, unit_label, position) VALUES (?, ?, ?, ?)`,
			p.ID, p.Label, p.UnitLabel, i,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}
