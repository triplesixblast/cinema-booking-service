package domain

import (
	"strings"
	"time"
)

type Role string

const (
	RoleCustomer Role = "customer"
	RoleAdmin    Role = "admin"
	RoleRoot     Role = "root" // главный администратор, он один и только он назначает остальных
)

func (r Role) Valid() bool {
	return r == RoleCustomer || r == RoleAdmin || r == RoleRoot
}

type Customer struct {
	ID           int32
	FullName     string
	Email        string
	Phone        string
	PasswordHash string
	Role         Role
	CreatedAt    time.Time
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
