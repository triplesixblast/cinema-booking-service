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

func (r *Customers) List(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Customer], error) {
	pattern := likePattern(q.Search)
	rows, err := r.db.queries(ctx).ListCustomers(ctx, sqlcgen.ListCustomersParams{
		Pattern:   pattern,
		RowLimit:  q.Limit,
		RowOffset: q.Offset,
	})
	if err != nil {
		return domain.Page[domain.Customer]{}, fmt.Errorf("list customers: %w", mapError(err))
	}

	customers := make([]domain.Customer, len(rows))
	var firstTotal int64
	for i, row := range rows {
		customers[i] = toCustomer(sqlcgen.Customer{
			ID:        row.ID,
			FullName:  row.FullName,
			Email:     row.Email,
			Phone:     row.Phone,
			CreatedAt: row.CreatedAt,
			Role:      row.Role,
		})
	}
	if len(rows) > 0 {
		firstTotal = rows[0].Total
	}
	total, err := pageTotal(ctx, firstTotal, len(rows), q.Offset, func(ctx context.Context) (int64, error) {
		return r.db.queries(ctx).CountCustomers(ctx, pattern)
	})
	if err != nil {
		return domain.Page[domain.Customer]{}, fmt.Errorf("count customers: %w", mapError(err))
	}
	return domain.Page[domain.Customer]{Items: customers, Total: total}, nil
}

func (r *Customers) Update(ctx context.Context, id int32, in domain.CustomerUpdate) (domain.Customer, error) {
	row, err := r.db.queries(ctx).UpdateCustomer(ctx, sqlcgen.UpdateCustomerParams{
		ID:       id,
		FullName: in.FullName,
		Email:    in.Email,
		Phone:    nullIfEmpty(in.Phone),
		Role:     string(in.Role),
	})
	if err != nil {
		return domain.Customer{}, fmt.Errorf("update customer %d: %w", id, mapError(err))
	}
	return toCustomer(row), nil
}

func (r *Customers) Delete(ctx context.Context, id int32) error {
	n, err := r.db.queries(ctx).DeleteCustomer(ctx, id)
	if err != nil {
		return fmt.Errorf("delete customer %d: %w", id, mapDeleteError(err))
	}
	if n == 0 {
		return fmt.Errorf("delete customer %d: %w", id, domain.ErrNotFound)
	}
	return nil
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
