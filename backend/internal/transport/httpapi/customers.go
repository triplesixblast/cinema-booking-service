package httpapi

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type customerUpdateRequest struct {
	FullName string `json:"full_name" validate:"notblank,max=150"`
	Email    string `json:"email"     validate:"required,email,max=150"`
	Phone    string `json:"phone"     validate:"omitempty,phone"`
	Role     string `json:"role"      validate:"required,oneof=customer admin"`
}

func (h *catalogHandler) listCustomers(c *echo.Context) error {
	q, err := bindList(c)
	if err != nil {
		return err
	}
	page, err := h.catalog.Customers(c.Request().Context(), q)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toPage(page, q, toCustomerResponse))
}

func (h *catalogHandler) customer(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	customer, err := h.catalog.Customer(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toCustomerResponse(customer))
}

func (h *catalogHandler) updateCustomer(c *echo.Context) error {
	actor, ok := principalFrom(c)
	if !ok {
		return domain.ErrUnauthenticated
	}
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var req customerUpdateRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	customer, err := h.catalog.UpdateCustomer(c.Request().Context(), actor, id, domain.CustomerUpdate{
		FullName: req.FullName,
		Email:    req.Email,
		Phone:    req.Phone,
		Role:     domain.Role(req.Role),
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toCustomerResponse(customer))
}

func (h *catalogHandler) deleteCustomer(c *echo.Context) error {
	actor, ok := principalFrom(c)
	if !ok {
		return domain.ErrUnauthenticated
	}
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.catalog.DeleteCustomer(c.Request().Context(), actor, id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
