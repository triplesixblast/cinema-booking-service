package postgres

import (
	"context"
	"fmt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres/sqlcgen"
)

type Customers struct {
	db *DB
}

func NewCustomers(db *DB) *Customers {
	return &Customers{db: db}
}

func (r *Customers) Create(ctx context.Context, c domain.Customer) (domain.Customer, error) {
	row, err := r.db.queries(ctx).CreateCustomer(ctx, sqlcgen.CreateCustomerParams{
		FullName:     c.FullName,
		Email:        c.Email,
		Phone:        nullIfEmpty(c.Phone),
		PasswordHash: c.PasswordHash,
		Role:         string(c.Role),
	})
	if err != nil {
		return domain.Customer{}, fmt.Errorf("create customer: %w", mapError(err))
	}
	return toCustomer(row), nil
}

func (r *Customers) ByID(ctx context.Context, id int32) (domain.Customer, error) {
	row, err := r.db.queries(ctx).GetCustomerByID(ctx, id)
	if err != nil {
		return domain.Customer{}, fmt.Errorf("get customer by id: %w", mapError(err))
	}
	return toCustomer(row), nil
}

func (r *Customers) ByEmail(ctx context.Context, email string) (domain.Customer, error) {
	row, err := r.db.queries(ctx).GetCustomerByEmail(ctx, email)
	if err != nil {
		return domain.Customer{}, fmt.Errorf("get customer by email: %w", mapError(err))
	}
	return toCustomer(row), nil
}

func toCustomer(row sqlcgen.Customer) domain.Customer {
	c := domain.Customer{
		ID:           row.ID,
		FullName:     row.FullName,
		Email:        row.Email,
		PasswordHash: row.PasswordHash,
		Role:         domain.Role(row.Role),
		CreatedAt:    row.CreatedAt,
	}
	if row.Phone != nil {
		c.Phone = *row.Phone
	}
	return c
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
