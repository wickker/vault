package services

import (
	"context"

	"vault/openapi"
)

const staleClientMessage = "This version of Vault is out of date. Reload the app."

// (GET /migration/status)
func (v *VaultService) GetMigrationStatus(ctx context.Context, _ openapi.GetMigrationStatusRequestObject) (openapi.GetMigrationStatusResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.GetMigrationStatus4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	row, err := v.queries.GetMigrationStatus(ctx, user.ID)
	if err != nil {
		logger.Err(err).Msg("Unable to count version 1 rows.")
		return openapi.GetMigrationStatus5XXJSONResponse(serverError(ctx)), nil
	}
	return openapi.GetMigrationStatus200JSONResponse{
		Categories: row.Categories,
		Items:      row.Items,
		Records:    row.Records,
		Total:      row.Categories + row.Items + row.Records,
	}, nil
}

func (v *VaultService) writeBlocked(ctx context.Context, userID string, version openapi.EncVersion) (bool, error) {
	if version != openapi.EncVersionServer {
		return false, nil
	}
	return v.queries.HasUserKeys(ctx, userID)
}
