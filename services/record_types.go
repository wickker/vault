package services

import (
	"context"

	"vault/db/sqlc"
	"vault/openapi"
)

func (v *VaultService) GetRecordTypes(ctx context.Context, _ openapi.GetRecordTypesRequestObject) (openapi.GetRecordTypesResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.GetRecordTypes4XXJSONResponse(unauthorized()), nil
	}

	recordTypes, err := v.queries.ListRecordTypesByUser(ctx, userID)
	if err != nil {
		logger.Err(err).Msg("Unable to list record types.")
		return openapi.GetRecordTypes5XXJSONResponse(serverError(ctx)), nil
	}

	result := openapi.GetRecordTypes200JSONResponse{}
	for _, recordType := range recordTypes {
		result = append(result, openapi.RecordTypeWithCount{
			Id:          recordType.ID,
			Name:        recordType.Name,
			IsHidden:    recordType.IsHidden,
			EncVersion:  openapi.EncVersion(recordType.EncVersion),
			RecordCount: recordType.RecordCount,
		})
	}

	return result, nil
}

func (v *VaultService) CreateRecordType(ctx context.Context, request openapi.CreateRecordTypeRequestObject) (openapi.CreateRecordTypeResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.CreateRecordType4XXJSONResponse(unauthorized()), nil
	}

	version := encVersion(request.Body.EncVersion)
	if version != openapi.EncVersionClient {
		return openapi.CreateRecordType4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	recordType, err := v.queries.CreateRecordType(ctx, sqlc.CreateRecordTypeParams{
		Name:        request.Body.Name,
		IsHidden:    request.Body.IsHidden,
		ClerkUserID: userID,
		EncVersion:  int16(version),
	})
	if err != nil {
		logger.Err(err).Msg("Unable to create record type.")
		return openapi.CreateRecordType5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.CreateRecordType201JSONResponse{
		Id:         recordType.ID,
		Name:       recordType.Name,
		IsHidden:   recordType.IsHidden,
		EncVersion: openapi.EncVersion(recordType.EncVersion),
	}, nil
}

func (v *VaultService) DeleteRecordType(ctx context.Context, request openapi.DeleteRecordTypeRequestObject) (openapi.DeleteRecordTypeResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.DeleteRecordType4XXJSONResponse(unauthorized()), nil
	}

	_, err = v.queries.DeleteRecordType(ctx, sqlc.DeleteRecordTypeParams{
		ID:          request.RecordTypeId,
		ClerkUserID: userID,
	})
	if err != nil {
		logger.Err(err).Int32("record_type_id", request.RecordTypeId).Msg("Unable to delete record type.")
		if isNotFound(err) {
			return openapi.DeleteRecordType4XXJSONResponse(notFound()), nil
		}
		return openapi.DeleteRecordType5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.DeleteRecordType204Response{}, nil
}

func (v *VaultService) UpdateRecordType(ctx context.Context, request openapi.UpdateRecordTypeRequestObject) (openapi.UpdateRecordTypeResponseObject, error) {
	userID, logger, err := v.caller(ctx)
	if err != nil {
		return openapi.UpdateRecordType4XXJSONResponse(unauthorized()), nil
	}

	version := encVersion(request.Body.EncVersion)
	if version != openapi.EncVersionClient {
		return openapi.UpdateRecordType4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	recordType, err := v.queries.UpdateRecordType(ctx, sqlc.UpdateRecordTypeParams{
		ID:          request.RecordTypeId,
		Name:        request.Body.Name,
		IsHidden:    request.Body.IsHidden,
		ClerkUserID: userID,
	})
	if err != nil {
		logger.Err(err).Int32("record_type_id", request.RecordTypeId).Msg("Unable to update record type.")
		if isNotFound(err) {
			return openapi.UpdateRecordType4XXJSONResponse(notFound()), nil
		}
		return openapi.UpdateRecordType5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.UpdateRecordType200JSONResponse{
		Id:         recordType.ID,
		Name:       recordType.Name,
		IsHidden:   recordType.IsHidden,
		EncVersion: openapi.EncVersion(recordType.EncVersion),
	}, nil
}
