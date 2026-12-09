package services

import (
	"context"
	"errors"
	"github.com/clerk/clerk-sdk-go/v2"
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

// caller returns the signed-in user and a logger that carries their ID. The
// error means there is no user, and the handler answers 401.
func (v *VaultService) caller(ctx context.Context) (*clerk.User, zerolog.Logger, error) {
	logger := reqctx.Logger(ctx)
	user, ok := reqctx.User(ctx)
	if !ok {
		err := errors.New("failed to read clerk user from context")
		logger.Err(err).Msg("Unable to read clerk user from context.")
		return nil, logger, err
	}
	return user, logger.With().Str("user_id", user.ID).Logger(), nil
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
