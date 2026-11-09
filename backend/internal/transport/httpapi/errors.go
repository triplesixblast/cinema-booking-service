package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
)

const statusClientClosedRequest = 499

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type apiError struct {
	status  int
	code    string
	message string
}

func resolveError(err error) apiError {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return apiError{http.StatusServiceUnavailable, "timeout", "Сервер не успел обработать запрос, попробуйте ещё раз"}
	case errors.Is(err, context.Canceled):
		return apiError{statusClientClosedRequest, "request_canceled", "Запрос отменён"}
	}
	return fromStatus(echo.StatusCode(err))
}

func fromStatus(status int) apiError {
	switch status {
	case http.StatusBadRequest:
		return apiError{status, "bad_request", "Некорректный запрос"}
	case http.StatusUnauthorized:
		return apiError{status, "unauthorized", "Требуется вход в систему"}
	case http.StatusForbidden:
		return apiError{status, "forbidden", "Недостаточно прав"}
	case http.StatusNotFound:
		return apiError{status, "not_found", "Ресурс не найден"}
	case http.StatusMethodNotAllowed:
		return apiError{status, "method_not_allowed", "Метод не поддерживается"}
	case http.StatusRequestEntityTooLarge:
		return apiError{status, "payload_too_large", "Слишком большой запрос"}
	case http.StatusUnsupportedMediaType:
		return apiError{status, "unsupported_media_type", "Неподдерживаемый формат данных"}
	case http.StatusTooManyRequests:
		return apiError{status, "too_many_requests", "Слишком много запросов, попробуйте позже"}
	case http.StatusServiceUnavailable:
		return apiError{status, "service_unavailable", "Сервис временно недоступен"}
	default:
		return apiError{http.StatusInternalServerError, "internal", "Внутренняя ошибка сервера"}
	}
}

func errorHandler(log *slog.Logger) echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		if resp, _ := echo.UnwrapResponse(c.Response()); resp != nil && resp.Committed {
			return
		}

		ae := resolveError(err)
		ctx := c.Request().Context()
		if ae.status >= http.StatusInternalServerError {
			log.ErrorContext(ctx, "request failed", slog.Int("status", ae.status), slog.Any("error", err))
		}

		var writeErr error
		if c.Request().Method == http.MethodHead {
			writeErr = c.NoContent(ae.status)
		} else {
			writeErr = c.JSON(ae.status, errorBody{Error: errorPayload{Code: ae.code, Message: ae.message}})
		}
		if writeErr != nil {
			log.WarnContext(ctx, "write error response", slog.Any("error", writeErr))
		}
	}
}
