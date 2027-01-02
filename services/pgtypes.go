package services

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

func nullIfZeroInt4(p *int32) pgtype.Int4 {
	if p != nil && *p != 0 {
		return pgtype.Int4{Int32: *p, Valid: true}
	}
	return pgtype.Int4{}
}

func containsPattern(p *string) pgtype.Text {
	if p != nil && *p != "" {
		return pgtype.Text{String: fmt.Sprintf("%%%s%%", *p), Valid: true}
	}
	return pgtype.Text{}
}

// wireTime keeps trailing zeros, which time.RFC3339Nano drops, because the frontend sorts these dates as text.
func wireTime(t pgtype.Timestamp) string {
	return t.Time.Format("2006-01-02T15:04:05.000000Z07:00")
}
