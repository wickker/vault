package services

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

// pgInt4 maps nil and 0 to NULL.
func pgInt4(p *int32) pgtype.Int4 {
	if p != nil && *p != 0 {
		return pgtype.Int4{Int32: *p, Valid: true}
	}
	return pgtype.Int4{}
}

// pgLikeText maps nil and "" to NULL, and wraps anything else for a LIKE match.
func pgLikeText(p *string) pgtype.Text {
	if p != nil && *p != "" {
		return pgtype.Text{String: fmt.Sprintf("%%%s%%", *p), Valid: true}
	}
	return pgtype.Text{}
}
