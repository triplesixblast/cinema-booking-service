package postgres

import (
	"context"
	"fmt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres/sqlcgen"
)

type RefreshTokens struct {
	db *DB
}

func NewRefreshTokens(db *DB) *RefreshTokens {
	return &RefreshTokens{db: db}
}

func (r *RefreshTokens) Create(ctx context.Context, t domain.RefreshToken) error {
	err := r.db.queries(ctx).CreateRefreshToken(ctx, sqlcgen.CreateRefreshTokenParams{
		CustomerID: t.CustomerID,
		TokenHash:  t.TokenHash,
		ExpiresAt:  t.ExpiresAt,
	})
	if err != nil {
		return fmt.Errorf("create refresh token: %w", mapError(err))
	}
	return nil
}

func (r *RefreshTokens) RevokeActive(ctx context.Context, hash []byte) (int32, error) {
	customerID, err := r.db.queries(ctx).RevokeActiveRefreshToken(ctx, hash)
	if err != nil {
		return 0, fmt.Errorf("revoke refresh token: %w", mapError(err))
	}
	return customerID, nil
}

func (r *RefreshTokens) ByHash(ctx context.Context, hash []byte) (domain.RefreshToken, error) {
	row, err := r.db.queries(ctx).GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		return domain.RefreshToken{}, fmt.Errorf("get refresh token: %w", mapError(err))
	}
	return domain.RefreshToken{
		ID:         row.ID,
		CustomerID: row.CustomerID,
		TokenHash:  row.TokenHash,
		ExpiresAt:  row.ExpiresAt,
		RevokedAt:  row.RevokedAt,
		CreatedAt:  row.CreatedAt,
	}, nil
}

func (r *RefreshTokens) RevokeAll(ctx context.Context, customerID int32) error {
	if err := r.db.queries(ctx).RevokeCustomerRefreshTokens(ctx, customerID); err != nil {
		return fmt.Errorf("revoke customer refresh tokens: %w", mapError(err))
	}
	return nil
}
