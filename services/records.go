package services

import (
	"context"
	"fmt"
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

	// check that item belongs to user
	item, err := v.queries.GetItem(ctx, request.Params.ItemId)
	if err != nil {
		logger.Err(err).Int32("item_id", request.Params.ItemId).Msg("Unable to get item.")
		return openapi.GetRecordsByItem5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}
	if item.ClerkUserID != user.ID {
		err = fmt.Errorf("requested item does not belong to user")
		logger.Err(err).Int32("item_id", request.Params.ItemId).Msg("Item does not belong to user.")
		return openapi.GetRecordsByItem5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	recordsByItem, err := v.queries.ListRecordsByItemId(ctx, request.Params.ItemId)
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

	// check that item belongs to user
	item, err := v.queries.GetItem(ctx, request.Body.ItemId)
	if err != nil {
		logger.Err(err).Int32("item_id", request.Body.ItemId).Msg("Unable to get item.")
		return openapi.CreateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}
	if item.ClerkUserID != user.ID {
		err = fmt.Errorf("requested item does not belong to user")
		logger.Err(err).Int32("item_id", request.Body.ItemId).Msg("Item does not belong to user.")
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
	record, err := v.queries.CreateRecord(ctx, sqlc.CreateRecordParams{Name: request.Body.Name, Value: encrypted, ItemID: request.Body.ItemId})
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

	// check that record belongs to user
	recordUserID, err := v.queries.GetRecordUserID(ctx, request.RecordId)
	if err != nil {
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Unable to get record user ID.")
		return openapi.DeleteRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}
	if recordUserID != user.ID {
		err = fmt.Errorf("requested item does not belong to user")
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Record does not belong to user.")
		return openapi.DeleteRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	record, err := v.queries.DeleteRecord(ctx, request.RecordId)
	if err != nil || record.ID == 0 {
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Unable to delete record.")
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

	// check that record belongs to user
	recordUserID, err := v.queries.GetRecordUserID(ctx, request.RecordId)
	if err != nil {
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Unable to get record user ID.")
		return openapi.UpdateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}
	if recordUserID != user.ID {
		err = fmt.Errorf("requested item does not belong to user")
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Record does not belong to user.")
		return openapi.UpdateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}

	encrypted, err := utils.Encrypt(request.Body.Value, []byte(v.encryptionKey))
	if err != nil {
		logger.Err(err).Msg("Unable to encrypt record value.")
		return openapi.UpdateRecord5XXJSONResponse{Body: openapi.Error{
			Message: err.Error(),
		}, StatusCode: 500}, nil
	}
	record, err := v.queries.UpdateRecord(ctx, sqlc.UpdateRecordParams{
		Name:  request.Body.Name,
		Value: encrypted,
		ID:    request.RecordId,
	})
	if err != nil || record.ID == 0 {
		logger.Err(err).Int32("record_id", request.RecordId).Msg("Unable to update record.")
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
