package repository

import (
	"fmt"

	"github.com/alextreichler/personal-website/internal/models"
)

const designCols = `id, title, slug, summary, notes, details, file, cover, spin, status, featured, created_at, updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanDesign(s scanner) (*models.Design, error) {
	d := &models.Design{}
	err := s.Scan(&d.ID, &d.Title, &d.Slug, &d.Summary, &d.Notes, &d.Details, &d.File, &d.Cover, &d.Spin, &d.Status, &d.Featured, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// SaveDesign inserts the design when ID is 0 and updates it otherwise.
// Only one design can be featured, so featuring one clears the others.
func (d *Database) SaveDesign(m *models.Design) error {
	tx, err := d.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if m.Featured {
		if _, err := tx.Exec(`UPDATE designs SET featured = 0 WHERE id != ?`, m.ID); err != nil {
			return err
		}
	}
	if m.ID == 0 {
		res, err := tx.Exec(`INSERT INTO designs (title, slug, summary, notes, details, file, cover, spin, status, featured, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			m.Title, m.Slug, m.Summary, m.Notes, m.Details, m.File, m.Cover, m.Spin, m.Status, m.Featured, m.CreatedAt, m.UpdatedAt)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		m.ID = int(id)
	} else if _, err := tx.Exec(`UPDATE designs SET title=?, summary=?, notes=?, details=?, file=?, cover=?, spin=?, status=?, featured=?, created_at=?, updated_at=? WHERE id=?`,
		m.Title, m.Summary, m.Notes, m.Details, m.File, m.Cover, m.Spin, m.Status, m.Featured, m.CreatedAt, m.UpdatedAt, m.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *Database) GetDesignBySlug(slug string) (*models.Design, error) {
	return scanDesign(d.Conn.QueryRow(`SELECT `+designCols+` FROM designs WHERE slug = ? AND deleted_at IS NULL`, slug))
}

func (d *Database) GetDesignByID(id int) (*models.Design, error) {
	return scanDesign(d.Conn.QueryRow(`SELECT `+designCols+` FROM designs WHERE id = ? AND deleted_at IS NULL`, id))
}

// GetDesigns returns designs newest first, optionally only the published ones.
func (d *Database) GetDesigns(publishedOnly bool) ([]*models.Design, error) {
	q := `SELECT ` + designCols + ` FROM designs WHERE deleted_at IS NULL`
	if publishedOnly {
		q += ` AND status = 'published'`
	}
	rows, err := d.Conn.Query(q + ` ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Design
	for rows.Next() {
		m, err := scanDesign(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteDesign hides the design and frees its slug. The uploaded file is kept.
func (d *Database) DeleteDesign(id int) error {
	_, err := d.Conn.Exec(`UPDATE designs SET deleted_at = CURRENT_TIMESTAMP, featured = 0, slug = slug || ? WHERE id = ? AND deleted_at IS NULL`, fmt.Sprintf("-deleted-%d", id), id)
	return err
}
