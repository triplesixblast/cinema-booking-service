package domain

import "time"

type Principal struct {
	CustomerID int32
	Role       Role
}

type RefreshToken struct {
	ID         int64
	CustomerID int32
	TokenHash  []byte
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
}
