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
		return openapi.GetRecordsByItem4XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 401}, nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	item, err := v.queries.GetItem(ctx, sqlc.GetItemParams{
		ID:          request.Params.ItemId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Params.ItemId).Msg("Unable to get item.")
		if isNotFound(err) {
			return openapi.GetRecordsByItem4XXJSONResponse{Body: notFound, StatusCode: 404}, nil
		}
		return openapi.GetRecordsByItem5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	recordsByItem, err := v.queries.ListRecordsByItemId(ctx, sqlc.ListRecordsByItemIdParams{
		ItemID:      request.Params.ItemId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Params.ItemId).Msg("Unable to list records by item.")
		return openapi.GetRecordsByItem5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	records := make([]openapi.Record, len(recordsByItem))
	for i, r := range recordsByItem {
		decrypted, err := utils.Decrypt(r.Value, []byte(v.encryptionKey))
		if err != nil {
			logger.Err(err).Int32("record_id", r.ID).Msg("Unable to decrypt value.")
			return openapi.GetRecordsByItem5XXJSONResponse{Body: openapi.Error{
				Message: err.Error(),
			}, StatusCode: 500}, nil
		}

		records[i] = openapi.Record{
			Id:    r.ID,
			Name:  r.Name,
			Value: decrypted,
		}
	}
	return openapi.GetRecordsByItem200JSONResponse{
		Id:      item.ID,
		Name:    item.Name,
		Records: records,
	}, nil
}

// (POST /records)
func (v *VaultService) CreateRecord(ctx context.Context, request openapi.CreateRecordRequestObject) (openapi.CreateRecordResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.CreateRecord4XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 401}, nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	item, err := v.queries.GetItem(ctx, sqlc.GetItemParams{
		ID:          request.Body.ItemId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Body.ItemId).Msg("Unable to get item.")
		if isNotFound(err) {
			return openapi.CreateRecord4XXJSONResponse{Body: notFound, StatusCode: 404}, nil
		}
		return openapi.CreateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	encrypted, err := utils.Encrypt(request.Body.Value, []byte(v.encryptionKey))
	if err != nil {
		logger.Err(err).Msg("Unable to encrypt record value.")
		return openapi.CreateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}
	record, err := v.queries.CreateRecord(ctx, sqlc.CreateRecordParams{Name: request.Body.Name, Value: encrypted, ItemID: item.ID})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Body.ItemId).Msg("Unable to create record.")
		return openapi.CreateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	return openapi.CreateRecord201JSONResponse{
		Id:    record.ID,
		Name:  record.Name,
		Value: request.Body.Value,
	}, nil
}

// (DELETE /records/{recordId})
func (v *VaultService) DeleteRecord(ctx context.Context, request openapi.DeleteRecordRequestObject) (openapi.DeleteRecordResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.DeleteRecord4XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 401}, nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	_, err = v.queries.DeleteRecord(ctx, sqlc.DeleteRecordParams{
		ID:          request.RecordId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Unable to delete record.")
		if isNotFound(err) {
			return openapi.DeleteRecord4XXJSONResponse{Body: notFound, StatusCode: 404}, nil
		}
		return openapi.DeleteRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	return openapi.DeleteRecord204Response{}, nil
}

// (PUT /records/{recordId})
func (v *VaultService) UpdateRecord(ctx context.Context, request openapi.UpdateRecordRequestObject) (openapi.UpdateRecordResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.UpdateRecord4XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 401}, nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	encrypted, err := utils.Encrypt(request.Body.Value, []byte(v.encryptionKey))
	if err != nil {
		logger.Err(err).Msg("Unable to encrypt record value.")
		return openapi.UpdateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}
	record, err := v.queries.UpdateRecord(ctx, sqlc.UpdateRecordParams{
		Name:        request.Body.Name,
		Value:       encrypted,
		ID:          request.RecordId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Unable to update record.")
		if isNotFound(err) {
			return openapi.UpdateRecord4XXJSONResponse{Body: notFound, StatusCode: 404}, nil
		}
		return openapi.UpdateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	return openapi.UpdateRecord200JSONResponse{
		Id:    record.ID,
		Value: request.Body.Value,
		Name:  record.Name,
	}, nil
}
