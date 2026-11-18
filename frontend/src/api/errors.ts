import type { components } from './schema'

type ErrorBody = components['schemas']['Error']['error']

export type ErrorCode = components['schemas']['ErrorCode']

// ApiError — ответ бэкенда с ошибкой. message уже по-русски, по code ветвится логика
export class ApiError extends Error {
  readonly status: number
  readonly code: ErrorCode
  readonly fields: Record<string, string>
  readonly seatIds: number[]

  constructor(status: number, body: unknown) {
    const error = errorBody(body) ?? fallback(status)
    super(error.message)
    this.name = 'ApiError'
    this.status = status
    this.code = error.code
    this.fields = error.fields ?? {}
    this.seatIds = error.seat_ids ?? []
  }
}

function errorBody(body: unknown): ErrorBody | undefined {
  if (typeof body !== 'object' || body === null || !('error' in body)) {
    return undefined
  }
  const { error } = body as { error: Partial<ErrorBody> | null }
  return typeof error?.code === 'string' && typeof error.message === 'string' ? (error as ErrorBody) : undefined
}

// ответ пришёл не от бэкенда: прокси до него не достучался или оборвалась связь
function fallback(status: number): ErrorBody {
  return status === 0 || status >= 502
    ? { code: 'service_unavailable', message: 'Сервер недоступен, попробуйте позже' }
    : { code: 'internal', message: 'Что-то пошло не так, попробуйте ещё раз' }
}

// unwrap отдаёт данные ответа openapi-fetch или бросает ApiError
export async function unwrap<T>(request: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  let result
  try {
    result = await request
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw err
    }
    throw new ApiError(0, undefined)
  }
  if (!result.response.ok) {
    throw new ApiError(result.response.status, result.error)
  }
  return result.data as T
}
