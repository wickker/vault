package services

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgtype"
	"vault/db/sqlc"
	"vault/openapi"
)

// (GET /categories)
func (v *VaultService) GetCategories(ctx context.Context, _ openapi.GetCategoriesRequestObject) (openapi.GetCategoriesResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.GetCategories4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	categories, err := v.queries.ListCategoriesByUser(ctx, user.ID)
	if err != nil {
		logger.Err(err).Msg("Unable to list categories.")
		return openapi.GetCategories5XXJSONResponse(serverError(ctx)), nil
	}

	result := openapi.GetCategories200JSONResponse{}
	for _, category := range categories {
		result = append(result, openapi.Category{
			Id:         category.ID,
			Name:       category.Name,
			Color:      category.Color,
			EncVersion: openapi.EncVersion(category.EncVersion),
		})
	}

	return result, nil
}

// (POST /categories)
func (v *VaultService) CreateCategory(ctx context.Context, request openapi.CreateCategoryRequestObject) (openapi.CreateCategoryResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.CreateCategory4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	version := encVersion(request.Body.EncVersion)
	blocked, err := v.writeBlocked(ctx, user.ID, version)
	if err != nil {
		logger.Err(err).Msg("Unable to check key bundle.")
		return openapi.CreateCategory5XXJSONResponse(serverError(ctx)), nil
	}
	if blocked {
		return openapi.CreateCategory4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	category, err := v.queries.CreateCategory(ctx, sqlc.CreateCategoryParams{
		Name:        request.Body.Name,
		Color:       request.Body.Color,
		ClerkUserID: user.ID,
		EncVersion:  int16(version),
	})
	if err != nil {
		logger.Err(err).Msg("Unable to create category.")
		return openapi.CreateCategory5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.CreateCategory201JSONResponse{
		Name:       category.Name,
		Id:         category.ID,
		Color:      category.Color,
		EncVersion: openapi.EncVersion(category.EncVersion),
	}, nil
}

// (DELETE /categories/{categoryId})
func (v *VaultService) DeleteCategory(ctx context.Context, request openapi.DeleteCategoryRequestObject) (openapi.DeleteCategoryResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.DeleteCategory4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	itemsWithCategory, err := v.queries.ListItemsByCategory(ctx, sqlc.ListItemsByCategoryParams{
		CategoryID: pgtype.Int4{
			Int32: request.CategoryId,
			Valid: true,
		},
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("category_id", request.CategoryId).Msg("Unable to get items by category.")
		return openapi.DeleteCategory5XXJSONResponse(serverError(ctx)), nil
	}
	if len(itemsWithCategory) > 0 {
		err := errors.New("category still has items associated with it")
		logger.Err(err).Int32("category_id", request.CategoryId).Msg("Unable to delete category.")
		return openapi.DeleteCategory4XXJSONResponse(conflict(err.Error())), nil
	}

	_, err = v.queries.DeleteCategory(ctx, sqlc.DeleteCategoryParams{
		ID:          request.CategoryId,
		ClerkUserID: user.ID,
	})
	if err != nil {
		logger.Err(err).Int32("category_id", request.CategoryId).Msg("Unable to delete category.")
		if isNotFound(err) {
			return openapi.DeleteCategory4XXJSONResponse(notFound()), nil
		}
		return openapi.DeleteCategory5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.DeleteCategory204Response{}, nil
}

// (PUT /categories/{categoryId})
func (v *VaultService) UpdateCategory(ctx context.Context, request openapi.UpdateCategoryRequestObject) (openapi.UpdateCategoryResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.UpdateCategory4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	version := encVersion(request.Body.EncVersion)
	blocked, err := v.writeBlocked(ctx, user.ID, version)
	if err != nil {
		logger.Err(err).Msg("Unable to check key bundle.")
		return openapi.UpdateCategory5XXJSONResponse(serverError(ctx)), nil
	}
	if blocked {
		return openapi.UpdateCategory4XXJSONResponse(conflict(staleClientMessage)), nil
	}

	category, err := v.queries.UpdateCategory(ctx, sqlc.UpdateCategoryParams{
		ID:          request.CategoryId,
		Name:        request.Body.Name,
		Color:       request.Body.Color,
		ClerkUserID: user.ID,
		EncVersion:  int16(version),
	})
	if err != nil {
		logger.Err(err).Int32("category_id", request.CategoryId).Msg("Unable to update category.")
		if isNotFound(err) {
			return openapi.UpdateCategory4XXJSONResponse(notFound()), nil
		}
		return openapi.UpdateCategory5XXJSONResponse(serverError(ctx)), nil
	}

	return openapi.UpdateCategory200JSONResponse{
		Id:         category.ID,
		Name:       category.Name,
		Color:      category.Color,
		EncVersion: openapi.EncVersion(category.EncVersion),
	}, nil
}
