package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"e-drive/internal/domain"
)

var _ domain.DuplicateReviews = (*Store)(nil)

// AddDuplicateReview implements domain.DuplicateReviews.
func (s *Store) AddDuplicateReview(ctx context.Context, kind string, members []domain.NodeRef, now time.Time) error {
	if len(members) == 0 {
		return fmt.Errorf("a review needs members: %w", domain.ErrInvalid)
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO duplicate_reviews (kind, created_at) VALUES (?, ?)`, kind, formatTime(now))
		if err != nil {
			return fmt.Errorf("insert review: %w", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, m := range members {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO duplicate_review_members (review_id, space_id, node_uuid) VALUES (?, ?, ?)`,
				id, m.SpaceID, m.NodeUUID); err != nil {
				return fmt.Errorf("insert review member: %w", err)
			}
		}
		return nil
	})
}

// ReviewedSets implements domain.DuplicateReviews.
func (s *Store) ReviewedSets(ctx context.Context, kind string) (domain.ReviewIndex, error) {
	idx := domain.ReviewIndex{ByNode: map[domain.NodeRef][]int64{}}
	rows, err := s.reader.QueryContext(ctx, `SELECT m.review_id, m.space_id, m.node_uuid FROM duplicate_review_members m
	    JOIN duplicate_reviews r ON r.id = m.review_id WHERE r.kind = ?`, kind)
	if err != nil {
		return idx, fmt.Errorf("list reviews: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var ref domain.NodeRef
		if err := rows.Scan(&id, &ref.SpaceID, &ref.NodeUUID); err != nil {
			return idx, fmt.Errorf("scan review: %w", err)
		}
		idx.ByNode[ref] = append(idx.ByNode[ref], id)
	}
	return idx, rows.Err()
}
