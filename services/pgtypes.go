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
