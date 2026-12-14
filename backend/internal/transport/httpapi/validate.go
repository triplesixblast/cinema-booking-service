package httpapi

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/go-playground/validator/v10/non-standard/validators"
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
	if err := v.RegisterValidation("notblank", validators.NotBlank); err != nil {
		panic(err)
	}
	if err := v.RegisterValidation("phone", phone); err != nil {
		panic(err)
	}
	return &requestValidator{v: v}
}

// встроенный e164 разрешает номер без плюса, а 89001112233 и +79001112233 — один и тот же телефон
var phoneRe = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)

func phone(fl validator.FieldLevel) bool {
	return phoneRe.MatchString(fl.Field().String())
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
			fields[fieldPath(fe)] = fieldMessage(fe)
		}
		return &validationError{fields: fields}
	}
	return err
}

// fieldPath — путь поля без имени структуры запроса: email, rows[1].seat_type
func fieldPath(fe validator.FieldError) string {
	if _, path, ok := strings.Cut(fe.Namespace(), "."); ok {
		return path
	}
	return fe.Field()
}

func fieldMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required", "notblank":
		return "Обязательное поле"
	case "http_url":
		return "Укажите ссылку HTTP или HTTPS"
	case "email":
		return "Некорректный email"
	case "phone":
		return "Телефон в формате +79001234567"
	case "min":
		switch fe.Kind() {
		case reflect.String:
			return fmt.Sprintf("Не короче %s символов", fe.Param())
		case reflect.Slice:
			return fmt.Sprintf("Элементов не меньше %s", fe.Param())
		default:
			return fmt.Sprintf("Не меньше %s", fe.Param())
		}
	case "max":
		switch fe.Kind() {
		case reflect.String:
			return fmt.Sprintf("Не длиннее %s символов", fe.Param())
		case reflect.Slice:
			return fmt.Sprintf("Элементов не больше %s", fe.Param())
		default:
			return fmt.Sprintf("Не больше %s", fe.Param())
		}
	case "gt":
		if fe.Kind() == reflect.Struct {
			return "Время должно быть в будущем"
		}
		return fmt.Sprintf("Больше %s", fe.Param())
	case "datetime":
		return "Дата в формате ГГГГ-ММ-ДД"
	case "oneof":
		return "Допустимые значения: " + strings.ReplaceAll(fe.Param(), " ", ", ")
	case "unique":
		return "Значения не должны повторяться"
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

func bindQuery(c *echo.Context, req any) error {
	if err := echo.BindQueryParams(c, req); err != nil {
		return err
	}
	return c.Validate(req)
}
