package httpapi

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"
)

type validationError struct {
	fields map[string]string
}

func (e *validationError) Error() string {
	return "validation failed: " + strings.Join(slices.Sorted(maps.Keys(e.fields)), ", ")
}

type requestValidator struct {
	v *validator.Validate
}

func newValidator() *requestValidator {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		return name
	})
	if err := v.RegisterValidation("maxbytes", maxBytes); err != nil {
		panic(err)
	}
	return &requestValidator{v: v}
}

func maxBytes(fl validator.FieldLevel) bool {
	limit, err := strconv.Atoi(fl.Param())
	if err != nil {
		panic(fmt.Sprintf("maxbytes: bad parameter %q", fl.Param()))
	}
	return len(fl.Field().String()) <= limit
}

func (rv *requestValidator) Validate(i any) error {
	err := rv.v.Struct(i)
	if verrs, ok := errors.AsType[validator.ValidationErrors](err); ok {
		fields := make(map[string]string, len(verrs))
		for _, fe := range verrs {
			fields[fe.Field()] = fieldMessage(fe)
		}
		return &validationError{fields: fields}
	}
	return err
}

func fieldMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "Обязательное поле"
	case "email":
		return "Некорректный email"
	case "e164":
		return "Телефон в формате +79001234567"
	case "min":
		return fmt.Sprintf("Не короче %s символов", fe.Param())
	case "max":
		return fmt.Sprintf("Не длиннее %s символов", fe.Param())
	case "maxbytes":
		return "Слишком длинное значение"
	default:
		return "Некорректное значение"
	}
}

func bindAndValidate(c *echo.Context, req any) error {
	if err := echo.BindBody(c, req); err != nil {
		return err
	}
	return c.Validate(req)
}
