package services

import (
	"context"
	"github.com/jackc/pgx/v5/pgtype"
	"vault/db/sqlc"
	"vault/openapi"
)

// (GET /items)
func (v *VaultService) GetItems(ctx context.Context, request openapi.GetItemsRequestObject) (openapi.GetItemsResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.GetItems4XXJSONResponse(unauthorized()), nil
	}

	items, err := v.queries.ListItemsByUser(ctx, sqlc.ListItemsByUserParams{
		ClerkUserID: userID,
		Name:        pgLikeText(request.Params.SearchPhrase),
		OrderBy:     string(request.Params.OrderBy),
		CategoryID:  pgInt4(request.Params.CategoryId),
	})
	if err != nil {
		logger.Err(err).Msg("Unable to list items.")
		return openapi.GetItems5XXJSONResponse(serverError(ctx)), nil
	}

	result := openapi.GetItems200JSONResponse{}
	for _, item := range items {
		result = append(result, openapi.Item{
			Id:         item.ID,
			Name:       item.Name,
			CreatedAt:  item.CreatedAt.Time.String(),
			CategoryId: item.CategoryID.Int32,
			EncVersion: openapi.EncVersion(item.EncVersion),
		})
	}

	return result, nil
}

// (POST /items)
func (v *VaultService) CreateItem(ctx context.Context, request openapi.CreateItemRequestObject) (openapi.CreateItemResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.CreateItem4XXJSONResponse(unauthorized()), nil
	}

	version := encVersion(request.Body.EncVersion)
	if version != openapi.EncVersionClient {
		return openapi.CreateItem4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	item, err := v.queries.CreateItem(ctx, sqlc.CreateItemParams{
		Name:        request.Body.Name,
		ClerkUserID: userID,
		CategoryID:  request.Body.CategoryId,
		EncVersion:  int16(version),
	})
	if err != nil {
		logger.Err(err).Int32("category_id", request.Body.CategoryId).Msg("Unable to create item.")
		if isNotFound(err) {
			return openapi.CreateItem4XXJSONResponse(notFound()), nil
		}
		return openapi.CreateItem5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.CreateItem201JSONResponse{
		Name:       item.Name,
		Id:         item.ID,
		CreatedAt:  item.CreatedAt.Time.String(),
		CategoryId: item.CategoryID.Int32,
		EncVersion: openapi.EncVersion(item.EncVersion),
	}, nil
}

// (DELETE /items/{itemId})
func (v *VaultService) DeleteItem(ctx context.Context, request openapi.DeleteItemRequestObject) (openapi.DeleteItemResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.DeleteItem4XXJSONResponse(unauthorized()), nil
	}

	tx, err := v.dbPool.Begin(ctx)
	if err != nil {
		logger.Err(err).Msg("Unable to begin transaction.")
		return openapi.DeleteItem5XXJSONResponse(serverError(ctx)), nil
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	qtx := v.queries.WithTx(tx)

	_, err = qtx.DeleteItem(ctx, sqlc.DeleteItemParams{
		ID:          request.ItemId,
		ClerkUserID: userID,
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.ItemId).Msg("Unable to delete item.")
		if isNotFound(err) {
			return openapi.DeleteItem4XXJSONResponse(notFound()), nil
		}
		return openapi.DeleteItem5XXJSONResponse(serverError(ctx)), nil
	}

	if _, err := qtx.DeleteRecords(ctx, sqlc.DeleteRecordsParams{
		ItemID:      request.ItemId,
		ClerkUserID: userID,
	}); err != nil {
		logger.Err(err).Int32("item_id", request.ItemId).Msg("Unable to delete records.")
		return openapi.DeleteItem5XXJSONResponse(serverError(ctx)), nil
	}

	if err := tx.Commit(ctx); err != nil {
		logger.Err(err).Msg("Unable to commit transaction.")
		return openapi.DeleteItem5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.DeleteItem204Response{}, nil
}

// (PUT /items/{itemId})
func (v *VaultService) UpdateItem(ctx context.Context, request openapi.UpdateItemRequestObject) (openapi.UpdateItemResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.UpdateItem4XXJSONResponse(unauthorized()), nil
	}

	version := encVersion(request.Body.EncVersion)
	if version != openapi.EncVersionClient {
		return openapi.UpdateItem4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	item, err := v.queries.UpdateItem(ctx, sqlc.UpdateItemParams{
		ID:          request.ItemId,
		Name:        request.Body.Name,
		ClerkUserID: userID,
		CategoryID: pgtype.Int4{
			Int32: request.Body.CategoryId,
			Valid: true,
		},
		EncVersion: int16(version),
	})
	if err != nil {
		logger.Err(err).Int32("item_id", request.ItemId).Msg("Unable to update item.")
		if isNotFound(err) {
			return openapi.UpdateItem4XXJSONResponse(notFound()), nil
		}
		return openapi.UpdateItem5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.UpdateItem200JSONResponse{
		Id:         item.ID,
		Name:       item.Name,
		CreatedAt:  item.CreatedAt.Time.String(),
		CategoryId: item.CategoryID.Int32,
		EncVersion: openapi.EncVersion(item.EncVersion),
	}, nil
}
