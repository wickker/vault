package services

import (
	"context"
	"vault/db/sqlc"
	"vault/openapi"
	"vault/utils"
)

// (GET /records)
func (v *VaultService) GetRecordsByItem(ctx context.Context, request openapi.GetRecordsByItemRequestObject) (openapi.GetRecordsByItemResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.GetRecordsByItem4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	item, err := v.queries.GetItem(ctx, sqlc.GetItemParams{
		ID:          request.Params.ItemId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Params.ItemId).Msg("Unable to get item.")
		if isNotFound(err) {
			return openapi.GetRecordsByItem4XXJSONResponse(notFound()), nil
		}
		return openapi.GetRecordsByItem5XXJSONResponse(serverError(ctx)), nil
	}

	recordsByItem, err := v.queries.ListRecordsByItemId(ctx, sqlc.ListRecordsByItemIdParams{
		ItemID:      request.Params.ItemId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Params.ItemId).Msg("Unable to list records by item.")
		return openapi.GetRecordsByItem5XXJSONResponse(serverError(ctx)), nil
	}

	records := make([]openapi.Record, len(recordsByItem))
	for i, r := range recordsByItem {
		value, err := v.openValue(openapi.EncVersion(r.EncVersion), r.Value)
		if err != nil {
			logger.Err(err).Int32("record_id", r.ID).Msg("Unable to decrypt value.")
			return openapi.GetRecordsByItem5XXJSONResponse(serverError(ctx)), nil
		}

		records[i] = openapi.Record{
			Id:         r.ID,
			Name:       r.Name,
			Value:      value,
			EncVersion: openapi.EncVersion(r.EncVersion),
		}
	}
	return openapi.GetRecordsByItem200JSONResponse{
		Id:         item.ID,
		Name:       item.Name,
		EncVersion: openapi.EncVersion(item.EncVersion),
		Records:    records,
	}, nil
}

// (POST /records)
func (v *VaultService) CreateRecord(ctx context.Context, request openapi.CreateRecordRequestObject) (openapi.CreateRecordResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.CreateRecord4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	version := encVersion(request.Body.EncVersion)
	blocked, err := v.writeBlocked(ctx, user.ID, version)
	if err != nil {
		logger.Err(err).Msg("Unable to check key bundle.")
		return openapi.CreateRecord5XXJSONResponse(serverError(ctx)), nil
	}
	if blocked {
		return openapi.CreateRecord4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	item, err := v.queries.GetItem(ctx, sqlc.GetItemParams{
		ID:          request.Body.ItemId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Body.ItemId).Msg("Unable to get item.")
		if isNotFound(err) {
			return openapi.CreateRecord4XXJSONResponse(notFound()), nil
		}
		return openapi.CreateRecord5XXJSONResponse(serverError(ctx)), nil
	}

	stored, err := v.sealValue(version, request.Body.Value)
	if err != nil {
		logger.Err(err).Msg("Unable to encrypt record value.")
		return openapi.CreateRecord5XXJSONResponse(serverError(ctx)), nil
	}
	record, err := v.queries.CreateRecord(ctx, sqlc.CreateRecordParams{Name: request.Body.Name, Value: stored, ItemID: item.ID, EncVersion: int16(version)})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Body.ItemId).Msg("Unable to create record.")
		return openapi.CreateRecord5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.CreateRecord201JSONResponse{
		Id:         record.ID,
		Name:       record.Name,
		Value:      request.Body.Value,
		EncVersion: version,
	}, nil
}

// (DELETE /records/{recordId})
func (v *VaultService) DeleteRecord(ctx context.Context, request openapi.DeleteRecordRequestObject) (openapi.DeleteRecordResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.DeleteRecord4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	_, err = v.queries.DeleteRecord(ctx, sqlc.DeleteRecordParams{
		ID:          request.RecordId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Unable to delete record.")
		if isNotFound(err) {
			return openapi.DeleteRecord4XXJSONResponse(notFound()), nil
		}
		return openapi.DeleteRecord5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.DeleteRecord204Response{}, nil
}

// (PUT /records/{recordId})
func (v *VaultService) UpdateRecord(ctx context.Context, request openapi.UpdateRecordRequestObject) (openapi.UpdateRecordResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.UpdateRecord4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	version := encVersion(request.Body.EncVersion)
	blocked, err := v.writeBlocked(ctx, user.ID, version)
	if err != nil {
		logger.Err(err).Msg("Unable to check key bundle.")
		return openapi.UpdateRecord5XXJSONResponse(serverError(ctx)), nil
	}
	if blocked {
		return openapi.UpdateRecord4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	stored, err := v.sealValue(version, request.Body.Value)
	if err != nil {
		logger.Err(err).Msg("Unable to encrypt record value.")
		return openapi.UpdateRecord5XXJSONResponse(serverError(ctx)), nil
	}
	record, err := v.queries.UpdateRecord(ctx, sqlc.UpdateRecordParams{
		Name:        request.Body.Name,
		Value:       stored,
		ID:          request.RecordId,
		ClerkUserID: user.ID,
		EncVersion:  int16(version),
	})
	if err != nil {
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Unable to update record.")
		if isNotFound(err) {
			return openapi.UpdateRecord4XXJSONResponse(notFound()), nil
		}
		return openapi.UpdateRecord5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.UpdateRecord200JSONResponse{
		Id:         record.ID,
		Value:      request.Body.Value,
		Name:       record.Name,
		EncVersion: version,
	}, nil
}

func (v *VaultService) sealValue(version openapi.EncVersion, value string) (string, error) {
	if version == openapi.EncVersionClient {
		return value, nil
	}
	return utils.Encrypt(value, []byte(v.encryptionKey))
}

func (v *VaultService) openValue(version openapi.EncVersion, stored string) (string, error) {
	if version == openapi.EncVersionClient {
		return stored, nil
	}
	return utils.Decrypt(stored, []byte(v.encryptionKey))
}
