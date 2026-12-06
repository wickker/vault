package services

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"vault/db/sqlc"
	"vault/openapi"
)

// (GET /keys)
func (v *VaultService) GetKeys(ctx context.Context, _ openapi.GetKeysRequestObject) (openapi.GetKeysResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.GetKeys4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	row, err := v.queries.GetUserKeys(ctx, user.ID)
	if err != nil {
		if isNotFound(err) {
			return openapi.GetKeys4XXJSONResponse(notFound()), nil
		}
		logger.Err(err).Msg("Unable to get key bundle.")
		return openapi.GetKeys5XXJSONResponse(serverError(ctx)), nil
	}

	bundle, err := toKeyBundle(row)
	if err != nil {
		logger.Err(err).Msg("Unable to read stored kdf params.")
		return openapi.GetKeys5XXJSONResponse(serverError(ctx)), nil
	}
	return openapi.GetKeys200JSONResponse(bundle), nil
}

// (POST /keys)
func (v *VaultService) CreateKeys(ctx context.Context, request openapi.CreateKeysRequestObject) (openapi.CreateKeysResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.CreateKeys4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	kdfParams, _ := json.Marshal(request.Body.KdfParams)

	row, err := v.queries.CreateUserKeys(ctx, sqlc.CreateUserKeysParams{
		ClerkUserID:        user.ID,
		Version:            int16(request.Body.Version),
		KdfParams:          kdfParams,
		KdfSalt:            request.Body.KdfSalt,
		WrappedKeyPassword: request.Body.WrappedKeyPassword,
		WrappedKeyRecovery: request.Body.WrappedKeyRecovery,
		VerifierHash:       hashVerifier(request.Body.Verifier),
	})
	bundleExists := isNotFound(err)
	if bundleExists {
		return openapi.CreateKeys4XXJSONResponse(conflict("key bundle already exists")), nil
	}
	if err != nil {
		logger.Err(err).Msg("Unable to create key bundle.")
		return openapi.CreateKeys5XXJSONResponse(serverError(ctx)), nil
	}

	bundle, err := toKeyBundle(row)
	if err != nil {
		logger.Err(err).Msg("Unable to read stored kdf params.")
		return openapi.CreateKeys5XXJSONResponse(serverError(ctx)), nil
	}
	return openapi.CreateKeys201JSONResponse(bundle), nil
}

// (PUT /keys/password)
func (v *VaultService) UpdatePasswordKey(ctx context.Context, request openapi.UpdatePasswordKeyRequestObject) (openapi.UpdatePasswordKeyResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.UpdatePasswordKey4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	kdfParams, _ := json.Marshal(request.Body.KdfParams)

	row, err := v.queries.UpdatePasswordKey(ctx, sqlc.UpdatePasswordKeyParams{
		KdfParams:          kdfParams,
		KdfSalt:            request.Body.KdfSalt,
		WrappedKeyPassword: request.Body.WrappedKeyPassword,
		VerifierHash:       hashVerifier(request.Body.Verifier),
		ClerkUserID:        user.ID,
	})
	if err != nil {
		if isNotFound(err) {
			hasKeys, err := v.queries.HasUserKeys(ctx, user.ID)
			if err != nil {
				logger.Err(err).Msg("Unable to check for key bundle.")
				return openapi.UpdatePasswordKey5XXJSONResponse(serverError(ctx)), nil
			}
			if !hasKeys {
				return openapi.UpdatePasswordKey4XXJSONResponse(notFound()), nil
			}
			logger.Warn().Msg("Password key update refused: verifier missing or wrong.")
			return openapi.UpdatePasswordKey4XXJSONResponse(forbidden()), nil
		}
		logger.Err(err).Msg("Unable to update password key.")
		return openapi.UpdatePasswordKey5XXJSONResponse(serverError(ctx)), nil
	}

	bundle, err := toKeyBundle(row)
	if err != nil {
		logger.Err(err).Msg("Unable to read stored kdf params.")
		return openapi.UpdatePasswordKey5XXJSONResponse(serverError(ctx)), nil
	}
	return openapi.UpdatePasswordKey200JSONResponse(bundle), nil
}

// (PUT /keys/verifier)
func (v *VaultService) SetKeyVerifier(ctx context.Context, request openapi.SetKeyVerifierRequestObject) (openapi.SetKeyVerifierResponseObject, error) {
	logger := v.getLogger(ctx)
	user, err := v.getUser(ctx)
	if err != nil {
		return openapi.SetKeyVerifier4XXJSONResponse(unauthorized()), nil
	}
	logger = logger.With().Str("user_id", user.ID).Logger()

	rows, err := v.queries.SetKeyVerifier(ctx, sqlc.SetKeyVerifierParams{
		VerifierHash: hashVerifier(&request.Body.Verifier),
		ClerkUserID:  user.ID,
	})
	if err != nil {
		logger.Err(err).Msg("Unable to set key verifier.")
		return openapi.SetKeyVerifier5XXJSONResponse(serverError(ctx)), nil
	}
	if rows == 1 {
		return openapi.SetKeyVerifier204Response{}, nil
	}

	hasKeys, err := v.queries.HasUserKeys(ctx, user.ID)
	if err != nil {
		logger.Err(err).Msg("Unable to check for key bundle.")
		return openapi.SetKeyVerifier5XXJSONResponse(serverError(ctx)), nil
	}
	if !hasKeys {
		return openapi.SetKeyVerifier4XXJSONResponse(notFound()), nil
	}
	return openapi.SetKeyVerifier4XXJSONResponse(conflict("verifier already set")), nil
}

func hashVerifier(verifier *openapi.KeyVerifier) []byte {
	if verifier == nil {
		return nil
	}
	sum := sha256.Sum256(*verifier)
	return sum[:]
}

func toKeyBundle(row sqlc.UserKey) (openapi.KeyBundle, error) {
	var kdfParams openapi.KdfParams
	if err := json.Unmarshal(row.KdfParams, &kdfParams); err != nil {
		return openapi.KeyBundle{}, err
	}
	return openapi.KeyBundle{
		Version:            openapi.KeyBundleVersion(row.Version),
		KdfParams:          kdfParams,
		KdfSalt:            row.KdfSalt,
		WrappedKeyPassword: row.WrappedKeyPassword,
		WrappedKeyRecovery: row.WrappedKeyRecovery,
		HasVerifier:        row.VerifierHash != nil,
	}, nil
}
