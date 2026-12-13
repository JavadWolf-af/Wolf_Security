package moderation

import (
	"context"
	"errors"
)

// ClearWarnings removes every warning recorded for the specified user in
// this group's isolated moderation database. It returns the number of rows
// deleted so callers can report whether anything was cleared.
func (r *Repository) ClearWarnings(ctx context.Context, userID int64) (int64, error) {
	if userID <= 0 {
		return 0, errors.New("warning target Telegram ID must be positive")
	}

	result, err := r.db.ExecContext(ctx, `DELETE FROM warnings WHERE user_id = ?`, userID)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}
