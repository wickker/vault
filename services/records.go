package services

import (
	"context"
	"vault/db/sqlc"
	"vault/openapi"
)

// (GET /records)
func (v *VaultService) GetRecordsByItem(ctx context.Context, request openapi.GetRecordsByItemRequestObject) (openapi.GetRecordsByItemResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.GetRecordsByItem4XXJSONResponse(unauthorized()), nil
	}

	item, err := v.queries.GetItem(ctx, sqlc.GetItemParams{
		ID:          request.Params.ItemId,
		ClerkUserID: userID,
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
		ClerkUserID: userID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Params.ItemId).Msg("Unable to list records by item.")
		return openapi.GetRecordsByItem5XXJSONResponse(serverError(ctx)), nil
	}

	records := make([]openapi.Record, len(recordsByItem))
	for i, r := range recordsByItem {
		records[i] = openapi.Record{
			Id:         r.ID,
			Name:       r.Name,
			Value:      r.Value,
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
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.CreateRecord4XXJSONResponse(unauthorized()), nil
	}

	version := encVersion(request.Body.EncVersion)
	if version != openapi.EncVersionClient {
		return openapi.CreateRecord4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	item, err := v.queries.GetItem(ctx, sqlc.GetItemParams{
		ID:          request.Body.ItemId,
		ClerkUserID: userID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.Body.ItemId).Msg("Unable to get item.")
		if isNotFound(err) {
			return openapi.CreateRecord4XXJSONResponse(notFound()), nil
		}
		return openapi.CreateRecord5XXJSONResponse(serverError(ctx)), nil
	}

	record, err := v.queries.CreateRecord(ctx, sqlc.CreateRecordParams{Name: request.Body.Name, Value: request.Body.Value, ItemID: item.ID, EncVersion: int16(version)})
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
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.DeleteRecord4XXJSONResponse(unauthorized()), nil
	}

	_, err = v.queries.DeleteRecord(ctx, sqlc.DeleteRecordParams{
		ID:          request.RecordId,
		ClerkUserID: userID,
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
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.UpdateRecord4XXJSONResponse(unauthorized()), nil
	}

	version := encVersion(request.Body.EncVersion)
	if version != openapi.EncVersionClient {
		return openapi.UpdateRecord4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	record, err := v.queries.UpdateRecord(ctx, sqlc.UpdateRecordParams{
		Name:        request.Body.Name,
		Value:       request.Body.Value,
		ID:          request.RecordId,
		ClerkUserID: userID,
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
