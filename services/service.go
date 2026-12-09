package services

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
	"vault/db/sqlc"
	"vault/openapi"
	"vault/reqctx"
)

type VaultService struct {
	queries *sqlc.Queries
	dbPool  *pgxpool.Pool
}

const staleClientMessage = "This version of Vault is out of date. Reload the app."

var _ openapi.StrictServerInterface = (*VaultService)(nil)

func NewVaultService(queries *sqlc.Queries, dbPool *pgxpool.Pool) *VaultService {
	return &VaultService{
		queries: queries,
		dbPool:  dbPool,
	}
}

// caller returns the signed-in user's ID and a logger that carries it. The
// error means there is no user ID, and the handler answers 401.
func (v *VaultService) caller(ctx context.Context) (string, zerolog.Logger, error) {
	logger := reqctx.Logger(ctx)
	userID, ok := reqctx.UserID(ctx)
	if !ok {
		err := errors.New("no user ID in the request context")
		logger.Err(err).Msg("Unable to read the user ID from context.")
		return "", logger, err
	}
	return userID, logger.With().Str("user_id", userID).Logger(), nil
}

func encVersion(sent *openapi.EncVersion) openapi.EncVersion {
	if sent == nil {
		return openapi.EncVersionServer
	}
	return *sent
}

func isNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
