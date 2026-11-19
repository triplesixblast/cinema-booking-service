package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const statusClientClosedRequest = 499

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	SeatIDs []int32           `json:"seat_ids,omitempty"`
}

type apiError struct {
	status     int
	code       string
	message    string
	fields     map[string]string
	seatIDs    []int32
	retryAfter time.Duration
}

var (
	apiNotFound     = apiError{status: http.StatusNotFound, code: "not_found", message: "Ресурс не найден"}
	apiUnauthorized = apiError{status: http.StatusUnauthorized, code: "unauthorized", message: "Требуется вход в систему"}
	apiForbidden    = apiError{status: http.StatusForbidden, code: "forbidden", message: "Недостаточно прав"}
)

var domainErrors = []struct {
	err error
	api apiError
}{
	{domain.ErrNotFound, apiNotFound},
	{domain.ErrInvalidInput, apiError{status: http.StatusBadRequest, code: "invalid_input", message: "Некорректные данные"}},
	{domain.ErrAlreadyExists, apiError{status: http.StatusConflict, code: "already_exists", message: "Такая запись уже есть"}},
	{domain.ErrHasDependents, apiError{status: http.StatusConflict, code: "has_dependents", message: "Запись используется в других данных, удалить её нельзя"}},
	{domain.ErrEmailTaken, apiError{status: http.StatusConflict, code: "email_taken", message: "Пользователь с таким email уже зарегистрирован"}},
	{domain.ErrSessionOverlap, apiError{status: http.StatusConflict, code: "session_overlap", message: "Сеанс пересекается с другим сеансом в этом зале"}},
	{domain.ErrSessionStarted, apiError{status: http.StatusBadRequest, code: "session_started", message: "Сеанс уже начался, продажа закрыта"}},
	{domain.ErrSessionHasTickets, apiError{status: http.StatusConflict, code: "session_has_tickets", message: "На сеанс уже проданы билеты: изменить можно только цену"}},
	{domain.ErrSeatTaken, apiError{status: http.StatusConflict, code: "seat_taken", message: "Место уже продано"}},
	{domain.ErrSeatLocked, apiError{status: http.StatusConflict, code: "seat_locked", message: "Место уже выбрал другой покупатель"}},
	{domain.ErrLockExpired, apiError{status: http.StatusGone, code: "lock_expired", message: "Бронь истекла или изменилась, выберите места заново"}},
	{domain.ErrIdempotencyKeyReused, apiError{status: http.StatusUnprocessableEntity, code: "idempotency_key_reused", message: "Этот Idempotency-Key уже использован для другого запроса"}},
	{domain.ErrRequestInProgress, apiError{status: http.StatusConflict, code: "request_in_progress", message: "Запрос с этим Idempotency-Key ещё выполняется"}},
	{domain.ErrTooManyRequests, apiError{status: http.StatusTooManyRequests, code: "too_many_requests", message: "Слишком много попыток, попробуйте через минуту"}},
	{domain.ErrSeatNotInHall, apiError{status: http.StatusBadRequest, code: "seat_not_in_hall", message: "Место не относится к залу сеанса"}},
	{domain.ErrRefundTooLate, apiError{status: http.StatusBadRequest, code: "refund_too_late", message: "Вернуть билеты можно не позже чем за час до начала сеанса"}},
	{domain.ErrOrderNotRefundable, apiError{status: http.StatusConflict, code: "order_not_refundable", message: "Заказ не оплачен или уже возвращён"}},
	{domain.ErrInvalidCredentials, apiError{status: http.StatusUnauthorized, code: "invalid_credentials", message: "Неверный email или пароль"}},
	{domain.ErrTokenExpired, apiError{status: http.StatusUnauthorized, code: "token_expired", message: "Срок действия входа истёк"}},
	{domain.ErrUnauthenticated, apiUnauthorized},
	{domain.ErrForbidden, apiForbidden},
	{domain.ErrSelfAction, apiError{status: http.StatusForbidden, code: "self_action_forbidden", message: "Нельзя удалить свою учётную запись"}},
	{domain.ErrRootOnly, apiError{status: http.StatusForbidden, code: "root_only", message: "Менять роли и учётные записи администраторов может только главный администратор"}},
	{domain.ErrRootProtected, apiError{status: http.StatusForbidden, code: "root_protected", message: "Главный администратор один: его нельзя удалить, понизить или назначить второго"}},
}

func resolveError(err error) apiError {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return apiError{status: http.StatusServiceUnavailable, code: "timeout", message: "Сервер не успел обработать запрос, попробуйте ещё раз"}
	case errors.Is(err, context.Canceled):
		return apiError{status: statusClientClosedRequest, code: "request_canceled", message: "Запрос отменён"}
	}
	if ve, ok := errors.AsType[*validationError](err); ok {
		return apiError{status: http.StatusBadRequest, code: "validation_failed", message: "Проверьте введённые данные", fields: ve.fields}
	}
	for _, d := range domainErrors {
		if errors.Is(err, d.err) {
			ae := d.api
			if ue, ok := errors.AsType[*domain.SeatsUnavailableError](err); ok {
				ae.seatIDs = ue.SeatIDs
			}
			if rl, ok := errors.AsType[*domain.RateLimitError](err); ok {
				ae.retryAfter = rl.RetryAfter
			}
			return ae
		}
	}
	return fromStatus(echo.StatusCode(err))
}

func fromStatus(status int) apiError {
	switch status {
	case http.StatusBadRequest:
		return apiError{status: status, code: "bad_request", message: "Некорректный запрос"}
	case http.StatusUnauthorized:
		return apiUnauthorized
	case http.StatusForbidden:
		return apiForbidden
	case http.StatusNotFound:
		return apiNotFound
	case http.StatusMethodNotAllowed:
		return apiError{status: status, code: "method_not_allowed", message: "Метод не поддерживается"}
	case http.StatusRequestEntityTooLarge:
		return apiError{status: status, code: "payload_too_large", message: "Слишком большой запрос"}
	case http.StatusUnsupportedMediaType:
		return apiError{status: status, code: "unsupported_media_type", message: "Неподдерживаемый формат данных"}
	case http.StatusTooManyRequests:
		return apiError{status: status, code: "too_many_requests", message: "Слишком много запросов, попробуйте позже"}
	case http.StatusServiceUnavailable:
		return apiError{status: status, code: "service_unavailable", message: "Сервис временно недоступен"}
	default:
		return apiError{status: http.StatusInternalServerError, code: "internal", message: "Внутренняя ошибка сервера"}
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
		if ae.status == http.StatusUnauthorized {
			c.Response().Header().Set(echo.HeaderWWWAuthenticate, `Bearer realm="cinema"`)
		}
		if ae.retryAfter > 0 {
			c.Response().Header().Set(echo.HeaderRetryAfter, strconv.Itoa(int(math.Ceil(ae.retryAfter.Seconds()))))
		}

		var writeErr error
		if c.Request().Method == http.MethodHead {
			writeErr = c.NoContent(ae.status)
		} else {
			writeErr = c.JSON(ae.status, errorBody{Error: errorPayload{
				Code: ae.code, Message: ae.message, Fields: ae.fields, SeatIDs: ae.seatIDs,
			}})
		}
		if writeErr != nil {
			log.WarnContext(ctx, "write error response", slog.Any("error", writeErr))
		}
	}
}
